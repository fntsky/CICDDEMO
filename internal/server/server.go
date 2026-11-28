package server

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

// Server owns the SQLite database, token signer, clock and embedded frontend.
type Server struct {
	db     *sql.DB
	secret []byte
	now    func() time.Time
	static http.Handler
}

// Options are the runtime knobs used by main and tests.
type Options struct {
	DBPath string
	Static http.Handler
	Now    func() time.Time
}

// New opens the database, applies the schema, seeds demo data and prepares the
// HTTP application. The returned server is ready to use as an http.Handler.
func New(opts Options) (*Server, error) {
	if opts.DBPath == "" {
		return nil, fmt.Errorf("database path is required")
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}

	db, err := openDatabase(opts.DBPath)
	if err != nil {
		return nil, err
	}

	secret, err := loadOrCreateSecret(secretPathFor(opts.DBPath))
	if err != nil {
		_ = db.Close()
		return nil, err
	}

	s := &Server{
		db:     db,
		secret: secret,
		now:    opts.Now,
		static: opts.Static,
	}
	if err := s.seed(opts.Now()); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("seed demo data: %w", err)
	}
	return s, nil
}

// Close releases the SQLite connection.
func (s *Server) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	trace := traceID()
	sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
	sw.Header().Set("X-Trace-Id", trace)
	sw.Header().Set("X-Content-Type-Options", "nosniff")

	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("trace=%s panic: %v\n%s", trace, rec, debug.Stack())
			if !sw.wrote {
				writeAPIError(sw, trace, internalError(fmt.Errorf("panic: %v", rec)))
			}
		}
		log.Printf("%s %s %d trace=%s dur=%s", r.Method, r.URL.RequestURI(), sw.status, trace, time.Since(start).Round(time.Millisecond))
	}()

	isAPI := r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/")
	if isAPI {
		s.handleAPI(sw, r, trace)
		return
	}

	if s.static != nil {
		s.static.ServeHTTP(sw, r)
		return
	}
	http.NotFound(sw, r)
}

func (s *Server) handleAPI(w http.ResponseWriter, r *http.Request, trace string) {
	rest := strings.TrimPrefix(r.URL.Path, "/api")
	rest = strings.TrimPrefix(rest, "/")
	if rest == "" {
		writeAPIError(w, trace, notFound("接口不存在"))
		return
	}
	parts := strings.Split(rest, "/")
	for _, part := range parts {
		if part == "" {
			writeAPIError(w, trace, notFound("接口不存在"))
			return
		}
	}

	// Login is the only public endpoint.
	if len(parts) == 2 && parts[0] == "auth" && parts[1] == "login" {
		if r.Method != http.MethodPost {
			writeAPIError(w, trace, notFound("接口不存在"))
			return
		}
		if err := s.handleLogin(w, r, trace); err != nil {
			writeAPIError(w, trace, err)
		}
		return
	}

	user, authErr := s.authenticateRequest(r)
	if authErr != nil {
		writeAPIError(w, trace, authErr)
		return
	}

	var apiErr *apiError
	switch {
	case len(parts) == 1 && parts[0] == "equipments":
		switch r.Method {
		case http.MethodGet:
			apiErr = s.handleListEquipments(w, r, trace, user)
		case http.MethodPost:
			apiErr = s.handleCreateEquipment(w, r, trace, user)
		default:
			apiErr = notFound("接口不存在")
		}

	case len(parts) == 2 && parts[0] == "equipments":
		id, ok := parsePathID(parts[1])
		if !ok {
			apiErr = notFound("设备不存在")
			break
		}
		if r.Method != http.MethodPatch {
			apiErr = notFound("接口不存在")
			break
		}
		apiErr = s.handleUpdateEquipment(w, r, trace, user, id)

	case len(parts) == 1 && parts[0] == "borrow-requests":
		switch r.Method {
		case http.MethodGet:
			apiErr = s.handleAdminListBorrowRequests(w, r, trace, user)
		case http.MethodPost:
			apiErr = s.handleCreateBorrowRequest(w, r, trace, user)
		default:
			apiErr = notFound("接口不存在")
		}

	case len(parts) == 2 && parts[0] == "borrow-requests" && parts[1] == "me":
		if r.Method != http.MethodGet {
			apiErr = notFound("接口不存在")
			break
		}
		apiErr = s.handleMyBorrowRequests(w, r, trace, user)

	case len(parts) == 2 && parts[0] == "borrow-requests":
		id, ok := parsePathID(parts[1])
		if !ok {
			apiErr = notFound("申请不存在")
			break
		}
		if r.Method != http.MethodGet {
			apiErr = notFound("接口不存在")
			break
		}
		apiErr = s.handleBorrowRequestDetail(w, r, trace, user, id)

	case len(parts) == 3 && parts[0] == "borrow-requests":
		id, ok := parsePathID(parts[1])
		if !ok {
			apiErr = notFound("申请不存在")
			break
		}
		if r.Method != http.MethodPost {
			apiErr = notFound("接口不存在")
			break
		}
		switch parts[2] {
		case "cancel":
			apiErr = s.handleCancelBorrowRequest(w, r, trace, user, id)
		case "review":
			apiErr = s.handleReviewBorrowRequest(w, r, trace, user, id)
		case "pickup":
			apiErr = s.handlePickupBorrowRequest(w, r, trace, user, id)
		case "return":
			apiErr = s.handleReturnBorrowRequest(w, r, trace, user, id)
		default:
			apiErr = notFound("接口不存在")
		}

	default:
		apiErr = notFound("接口不存在")
	}

	if apiErr != nil {
		writeAPIError(w, trace, apiErr)
	}
}

func parsePathID(raw string) (int64, bool) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}
