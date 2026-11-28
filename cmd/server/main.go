package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"labborrow/internal/server"
	"labborrow/web"
)

func main() {
	dbPath := envOr("DB_PATH", "data/labborrow.db")
	addr := envOr("ADDR", ":8080")

	app, err := server.New(server.Options{
		DBPath: dbPath,
		Static: web.Handler(),
	})
	if err != nil {
		log.Fatalf("启动失败：%v", err)
	}
	defer app.Close()

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           app,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("实验设备借用管理系统已启动：%s", displayURL(addr))
		log.Printf("SQLite 数据库：%s", dbPath)
		log.Printf("演示账号：stu_a / StuA@12345 · stu_b / StuB@12345 · admin / Admin@12345")
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP 服务启动失败：%v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("关闭服务时发生错误：%v", err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func displayURL(addr string) string {
	if addr == "" {
		addr = ":8080"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://localhost:8080"
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "localhost"
	}
	if port == "" {
		port = strconv.Itoa(8080)
	}
	return "http://" + net.JoinHostPort(host, port)
}
