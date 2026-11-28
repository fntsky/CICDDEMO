#!/usr/bin/env python3
"""Build the polished, directly readable CI/CD course handout.

The source of truth remains docs/ci-cd-course.md. This script adds a cover,
front matter, table of contents, diagrams, a consistent visual system, headers,
footers and an appendix, then writes both DOCX and a generated architecture
image. PDF conversion is performed with office_convert afterwards.
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

from docx import Document
from docx.enum.section import WD_SECTION
from docx.enum.table import WD_ALIGN_VERTICAL, WD_TABLE_ALIGNMENT
from docx.enum.text import WD_ALIGN_PARAGRAPH, WD_BREAK, WD_LINE_SPACING, WD_TAB_ALIGNMENT
from docx.oxml import OxmlElement
from docx.oxml.ns import qn
from docx.opc.constants import RELATIONSHIP_TYPE
from docx.shared import Cm, Inches, Pt, RGBColor
from PIL import Image, ImageDraw, ImageFont

ROOT = Path(__file__).resolve().parents[1]
DOCS = ROOT / "docs"
BUILD = ROOT / ".office-build"
SOURCE = DOCS / "ci-cd-course.md"
OUT_DOCX = DOCS / "CI-CD-实战课程-修订版.docx"
ASSET_ARCH = BUILD / "architecture.png"

# ---------------------------------------------------------------------------
# Design tokens
# ---------------------------------------------------------------------------
INK = "10242A"
INK_SOFT = "31464D"
MUTED = "6C7F84"
MUTED_LIGHT = "91A0A2"
BRAND = "0F766E"
BRAND_DEEP = "0B5B55"
BRAND_SOFT = "E2F2ED"
BRAND_PALE = "F2F8F5"
PAPER = "F4F6F2"
LINE = "DFE7E1"
LINE_STRONG = "C9D8D0"
AMBER = "A96912"
AMBER_SOFT = "FBEFE0"
DANGER = "B44545"
CODE_BG = "F5F8F5"
CODE_LINE = "DDE7E0"
WHITE = "FFFFFF"

CN_FONT = "Microsoft YaHei"
CN_FONT_BOLD = "Microsoft YaHei"
LATIN_FONT = "Segoe UI"
MONO_FONT = "Consolas"

WINDOWS_FONT_REGULAR = Path(r"C:\Windows\Fonts\msyh.ttc")
WINDOWS_FONT_BOLD = Path(r"C:\Windows\Fonts\msyhbd.ttc")

PAGE_WIDTH_CM = 16.4
FIG_COUNTER = 0


# ---------------------------------------------------------------------------
# XML helpers
# ---------------------------------------------------------------------------
def rgb(hex_color: str) -> RGBColor:
    return RGBColor.from_string(hex_color)


def set_cell_shading(cell, fill: str) -> None:
    tc_pr = cell._tc.get_or_add_tcPr()
    for old in tc_pr.findall(qn("w:shd")):
        tc_pr.remove(old)
    shd = OxmlElement("w:shd")
    shd.set(qn("w:fill"), fill)
    tc_pr.append(shd)


def set_cell_margins(cell, top=80, bottom=80, left=120, right=120) -> None:
    tc_pr = cell._tc.get_or_add_tcPr()
    tc_mar = tc_pr.find(qn("w:tcMar"))
    if tc_mar is None:
        tc_mar = OxmlElement("w:tcMar")
        tc_pr.append(tc_mar)
    for side, value in (("top", top), ("bottom", bottom), ("left", left), ("right", right)):
        node = tc_mar.find(qn(f"w:{side}"))
        if node is None:
            node = OxmlElement(f"w:{side}")
            tc_mar.append(node)
        node.set(qn("w:w"), str(value))
        node.set(qn("w:type"), "dxa")


def set_cell_width(cell, width_cm: float) -> None:
    tc_pr = cell._tc.get_or_add_tcPr()
    tc_w = tc_pr.find(qn("w:tcW"))
    if tc_w is None:
        tc_w = OxmlElement("w:tcW")
        tc_pr.append(tc_w)
    tc_w.set(qn("w:w"), str(int(width_cm * 567)))
    tc_w.set(qn("w:type"), "dxa")


def set_table_borders(table, color=LINE, size=4, inside=True) -> None:
    tbl_pr = table._tbl.tblPr
    borders = tbl_pr.find(qn("w:tblBorders"))
    if borders is not None:
        tbl_pr.remove(borders)
    borders = OxmlElement("w:tblBorders")
    edges = ["top", "left", "bottom", "right"]
    if inside:
        edges += ["insideH", "insideV"]
    for edge in edges:
        element = OxmlElement(f"w:{edge}")
        element.set(qn("w:val"), "single")
        element.set(qn("w:sz"), str(size))
        element.set(qn("w:space"), "0")
        element.set(qn("w:color"), color)
        borders.append(element)
    tbl_pr.append(borders)


def remove_table_borders(table) -> None:
    tbl_pr = table._tbl.tblPr
    borders = tbl_pr.find(qn("w:tblBorders"))
    if borders is not None:
        tbl_pr.remove(borders)
    borders = OxmlElement("w:tblBorders")
    for edge in ["top", "left", "bottom", "right", "insideH", "insideV"]:
        element = OxmlElement(f"w:{edge}")
        element.set(qn("w:val"), "nil")
        borders.append(element)
    tbl_pr.append(borders)


def set_table_width(table, width_cm: float = PAGE_WIDTH_CM) -> None:
    tbl_pr = table._tbl.tblPr
    tbl_w = tbl_pr.find(qn("w:tblW"))
    if tbl_w is None:
        tbl_w = OxmlElement("w:tblW")
        tbl_pr.append(tbl_w)
    tbl_w.set(qn("w:w"), str(int(width_cm * 567)))
    tbl_w.set(qn("w:type"), "dxa")
    table.alignment = WD_TABLE_ALIGNMENT.CENTER


def prevent_row_split(row) -> None:
    tr_pr = row._tr.get_or_add_trPr()
    if tr_pr.find(qn("w:cantSplit")) is None:
        tr_pr.append(OxmlElement("w:cantSplit"))


def repeat_header(row) -> None:
    tr_pr = row._tr.get_or_add_trPr()
    if tr_pr.find(qn("w:tblHeader")) is None:
        tr_pr.append(OxmlElement("w:tblHeader"))


def set_paragraph_shading(paragraph, fill: str) -> None:
    p_pr = paragraph._p.get_or_add_pPr()
    for old in p_pr.findall(qn("w:shd")):
        p_pr.remove(old)
    shd = OxmlElement("w:shd")
    shd.set(qn("w:fill"), fill)
    p_pr.append(shd)


def set_paragraph_bottom_border(paragraph, color=BRAND, size=8, space=6) -> None:
    p_pr = paragraph._p.get_or_add_pPr()
    borders = p_pr.find(qn("w:pBdr"))
    if borders is None:
        borders = OxmlElement("w:pBdr")
        p_pr.append(borders)
    bottom = OxmlElement("w:bottom")
    bottom.set(qn("w:val"), "single")
    bottom.set(qn("w:sz"), str(size))
    bottom.set(qn("w:space"), str(space))
    bottom.set(qn("w:color"), color)
    borders.append(bottom)


def set_paragraph_left_border(paragraph, color=BRAND, size=20) -> None:
    p_pr = paragraph._p.get_or_add_pPr()
    borders = p_pr.find(qn("w:pBdr"))
    if borders is None:
        borders = OxmlElement("w:pBdr")
        p_pr.append(borders)
    left = OxmlElement("w:left")
    left.set(qn("w:val"), "single")
    left.set(qn("w:sz"), str(size))
    left.set(qn("w:space"), "8")
    left.set(qn("w:color"), color)
    borders.append(left)


def set_run_font(run, *, latin=LATIN_FONT, east_asia=CN_FONT, size=None, bold=None,
                 italic=None, color=None, all_caps=None, underline=None) -> None:
    if latin:
        run.font.name = latin
    if size is not None:
        run.font.size = size
    if bold is not None:
        run.font.bold = bold
    if italic is not None:
        run.font.italic = italic
    if color is not None:
        run.font.color.rgb = rgb(color)
    if all_caps is not None:
        run.font.all_caps = all_caps
    if underline is not None:
        run.font.underline = underline
    r_pr = run._element.get_or_add_rPr()
    r_fonts = r_pr.find(qn("w:rFonts"))
    if r_fonts is None:
        r_fonts = OxmlElement("w:rFonts")
        r_pr.insert(0, r_fonts)
    if latin:
        r_fonts.set(qn("w:ascii"), latin)
        r_fonts.set(qn("w:hAnsi"), latin)
    if east_asia:
        r_fonts.set(qn("w:eastAsia"), east_asia)
    if color is not None:
        color_node = r_pr.find(qn("w:color"))
        if color_node is None:
            color_node = OxmlElement("w:color")
            r_pr.append(color_node)
        color_node.set(qn("w:val"), color)


def add_hyperlink(paragraph, text: str, url: str, *, size=None, color=BRAND, bold=False) -> None:
    part = paragraph.part
    r_id = part.relate_to(url, RELATIONSHIP_TYPE.HYPERLINK, is_external=True)
    hyperlink = OxmlElement("w:hyperlink")
    hyperlink.set(qn("r:id"), r_id)
    new_run = OxmlElement("w:r")
    r_pr = OxmlElement("w:rPr")
    run_fonts = OxmlElement("w:rFonts")
    run_fonts.set(qn("w:ascii"), LATIN_FONT)
    run_fonts.set(qn("w:hAnsi"), LATIN_FONT)
    run_fonts.set(qn("w:eastAsia"), CN_FONT)
    r_pr.append(run_fonts)
    if bold:
        r_pr.append(OxmlElement("w:b"))
    c = OxmlElement("w:color")
    c.set(qn("w:val"), color)
    r_pr.append(c)
    u = OxmlElement("w:u")
    u.set(qn("w:val"), "single")
    r_pr.append(u)
    if size is not None:
        sz = OxmlElement("w:sz")
        sz.set(qn("w:val"), str(int(size.pt * 2)))
        r_pr.append(sz)
    new_run.append(r_pr)
    t = OxmlElement("w:t")
    t.set(qn("xml:space"), "preserve")
    t.text = text
    new_run.append(t)
    hyperlink.append(new_run)
    paragraph._p.append(hyperlink)


def add_field(paragraph, instruction: str, fallback: str = "1") -> None:
    run = paragraph.add_run()
    begin = OxmlElement("w:fldChar")
    begin.set(qn("w:fldCharType"), "begin")
    run._r.append(begin)
    run = paragraph.add_run()
    instr = OxmlElement("w:instrText")
    instr.set(qn("xml:space"), "preserve")
    instr.text = f" {instruction} "
    run._r.append(instr)
    run = paragraph.add_run()
    separate = OxmlElement("w:fldChar")
    separate.set(qn("w:fldCharType"), "separate")
    run._r.append(separate)
    run = paragraph.add_run(fallback)
    set_run_font(run, size=Pt(8), color=MUTED)
    run = paragraph.add_run()
    end = OxmlElement("w:fldChar")
    end.set(qn("w:fldCharType"), "end")
    run._r.append(end)


# ---------------------------------------------------------------------------
# Markdown inline parsing
# ---------------------------------------------------------------------------
INLINE_RE = re.compile(
    r"(\*\*[^*]+\*\*"
    r"|`[^`]+`"
    r"|\[[^\]]+\]\([^)]+\)"
    r"|<https?://[^>]+>)"
)


def strip_inline_markup(text: str) -> str:
    text = re.sub(r"!\[[^\]]*\]\([^)]*\)", "", text)
    text = re.sub(r"\[([^\]]+)\]\([^)]*\)", r"\1", text)
    text = re.sub(r"<https?://[^>]+>", lambda m: m.group(0)[1:-1], text)
    text = text.replace("**", "").replace("`", "")
    return text


def add_rich_text(paragraph, text: str, *, size=Pt(10.5), color=INK_SOFT,
                  bold_all=False, italic=False) -> None:
    """Render a small subset of Markdown inline syntax into one paragraph."""
    text = text.replace("&nbsp;", " ")
    position = 0
    for match in INLINE_RE.finditer(text):
        if match.start() > position:
            run = paragraph.add_run(text[position:match.start()])
            set_run_font(run, size=size, color=color, bold=bold_all, italic=italic)
        token = match.group(0)
        if token.startswith("**") and token.endswith("**"):
            run = paragraph.add_run(token[2:-2].replace("`", ""))
            set_run_font(run, size=size, color=color, bold=True, italic=italic)
        elif token.startswith("`") and token.endswith("`"):
            run = paragraph.add_run(token[1:-1])
            set_run_font(run, latin=MONO_FONT, east_asia=CN_FONT, size=Pt(max(8, size.pt - 1.2)),
                         color=BRAND_DEEP, bold=False, italic=False)
            r_pr = run._element.get_or_add_rPr()
            shd = OxmlElement("w:shd")
            shd.set(qn("w:fill"), "EEF5F1")
            r_pr.append(shd)
        elif token.startswith("[") and "](" in token:
            label, url = re.match(r"\[([^\]]+)\]\(([^)]+)\)", token).groups()
            add_hyperlink(paragraph, strip_inline_markup(label), url, size=size, bold=bold_all)
        elif token.startswith("<http"):
            url = token[1:-1]
            add_hyperlink(paragraph, url, url, size=size, bold=bold_all)
        else:
            run = paragraph.add_run(strip_inline_markup(token))
            set_run_font(run, size=size, color=color, bold=bold_all, italic=italic)
        position = match.end()
    if position < len(text):
        run = paragraph.add_run(text[position:])
        set_run_font(run, size=size, color=color, bold=bold_all, italic=italic)


# ---------------------------------------------------------------------------
# Page / block builders
# ---------------------------------------------------------------------------
def set_paragraph_spacing(paragraph, *, before=0, after=6, line=1.35) -> None:
    pf = paragraph.paragraph_format
    pf.space_before = Pt(before)
    pf.space_after = Pt(after)
    pf.line_spacing = line


def add_body_paragraph(doc, text: str, *, space_after=5.0) -> None:
    paragraph = doc.add_paragraph()
    paragraph.alignment = WD_ALIGN_PARAGRAPH.JUSTIFY
    set_paragraph_spacing(paragraph, after=space_after, line=1.38)
    add_rich_text(paragraph, text, size=Pt(10.5), color=INK_SOFT)


def add_heading(doc, title: str, level: int, *, page_break=False) -> None:
    title = strip_inline_markup(title).strip()
    style_name = {1: "Heading 1", 2: "Heading 2", 3: "Heading 3"}.get(level, "Heading 3")
    paragraph = doc.add_paragraph(style=style_name)
    paragraph.paragraph_format.keep_with_next = True
    if page_break:
        paragraph.paragraph_format.page_break_before = True
    run = paragraph.add_run(title)
    if level == 1:
        set_paragraph_bottom_border(paragraph, BRAND, 12, 7)
        set_run_font(run, size=Pt(19), bold=True, color=BRAND_DEEP)
        paragraph.paragraph_format.space_before = Pt(2)
        paragraph.paragraph_format.space_after = Pt(12)
    elif level == 2:
        set_run_font(run, size=Pt(13), bold=True, color=INK)
        paragraph.paragraph_format.space_before = Pt(14)
        paragraph.paragraph_format.space_after = Pt(5)
    else:
        set_run_font(run, size=Pt(11.5), bold=True, color=BRAND_DEEP)
        paragraph.paragraph_format.space_before = Pt(10)
        paragraph.paragraph_format.space_after = Pt(3)


def add_bullet(doc, text: str) -> None:
    if text.startswith("[ ] "):
        paragraph = doc.add_paragraph()
        paragraph.paragraph_format.left_indent = Cm(0.75)
        paragraph.paragraph_format.first_line_indent = Cm(-0.45)
        set_paragraph_spacing(paragraph, after=3, line=1.3)
        check = paragraph.add_run("☐  ")
        set_run_font(check, size=Pt(10.5), color=BRAND)
        add_rich_text(paragraph, text[4:], size=Pt(10.5), color=INK_SOFT)
        return

    paragraph = doc.add_paragraph(style="List Bullet")
    set_paragraph_spacing(paragraph, after=3, line=1.3)
    paragraph.paragraph_format.left_indent = Cm(0.78)
    paragraph.paragraph_format.first_line_indent = Cm(-0.42)
    add_rich_text(paragraph, text, size=Pt(10.5), color=INK_SOFT)


def add_numbered(doc, number: str, text: str) -> None:
    paragraph = doc.add_paragraph()
    paragraph.paragraph_format.left_indent = Cm(0.8)
    paragraph.paragraph_format.first_line_indent = Cm(-0.52)
    set_paragraph_spacing(paragraph, after=3, line=1.3)
    num_run = paragraph.add_run(f"{number}.  ")
    set_run_font(num_run, size=Pt(10.5), color=BRAND, bold=True)
    add_rich_text(paragraph, text, size=Pt(10.5), color=INK_SOFT)


def add_code_block(doc, code: str, language: str = "") -> None:
    language = (language or "").strip().lower()
    if doc.paragraphs:
        previous = doc.paragraphs[-1]
        if previous.text.strip() and previous.style.name == "Normal":
            previous.paragraph_format.keep_with_next = True
    table = doc.add_table(rows=1, cols=1)
    table.alignment = WD_TABLE_ALIGNMENT.CENTER
    set_table_width(table)
    set_table_borders(table, color=CODE_LINE, size=4, inside=False)
    prevent_row_split(table.rows[0])
    cell = table.cell(0, 0)
    set_cell_shading(cell, CODE_BG)
    set_cell_margins(cell, top=120, bottom=120, left=170, right=170)
    cell.vertical_alignment = WD_ALIGN_VERTICAL.TOP
    first = cell.paragraphs[0]
    set_paragraph_spacing(first, after=2, line=1.0)
    if language:
        label = first.add_run(language.upper())
        set_run_font(label, latin=LATIN_FONT, east_asia=CN_FONT, size=Pt(7.5),
                     bold=True, color=BRAND)
    code_paragraph = cell.add_paragraph()
    set_paragraph_spacing(code_paragraph, after=0, line=1.15)
    lines = code.rstrip("\n").split("\n")
    for index, line in enumerate(lines):
        if index:
            code_paragraph.add_run().add_break()
        run = code_paragraph.add_run(line)
        set_run_font(run, latin=MONO_FONT, east_asia=CN_FONT, size=Pt(8.4),
                     color="253A3C")
    spacer = doc.add_paragraph()
    set_paragraph_spacing(spacer, after=2, line=0.7)
    set_run_font(spacer.add_run(""), size=Pt(2))


def add_table(doc, header: list[str], rows: list[list[str]]) -> None:
    if not header and not rows:
        return
    columns = max([len(header)] + [len(row) for row in rows])
    if columns == 0:
        return
    table = doc.add_table(rows=1 + len(rows), cols=columns)
    table.alignment = WD_TABLE_ALIGNMENT.CENTER
    set_table_width(table)
    set_table_borders(table, color=LINE, size=4)
    font_size = Pt(8.0 if columns >= 5 else 8.5 if columns == 4 else 9.0)
    col_width = PAGE_WIDTH_CM / columns

    def fill(cell, value: str, is_header=False, alt=False):
        set_cell_width(cell, col_width)
        if is_header:
            set_cell_shading(cell, BRAND_DEEP)
        elif alt:
            set_cell_shading(cell, "F8FAF7")
        else:
            set_cell_shading(cell, WHITE)
        set_cell_margins(cell, top=70, bottom=70, left=100, right=100)
        cell.vertical_alignment = WD_ALIGN_VERTICAL.CENTER if is_header else WD_ALIGN_VERTICAL.TOP
        paragraph = cell.paragraphs[0]
        set_paragraph_spacing(paragraph, after=0, line=1.2)
        paragraph.alignment = WD_ALIGN_PARAGRAPH.LEFT
        add_rich_text(
            paragraph,
            value,
            size=font_size,
            color=WHITE if is_header else INK_SOFT,
            bold_all=is_header,
        )

    for index in range(columns):
        value = header[index] if index < len(header) else ""
        fill(table.rows[0].cells[index], value, True)
    repeat_header(table.rows[0])
    prevent_row_split(table.rows[0])

    for row_index, values in enumerate(rows, start=1):
        for column_index in range(columns):
            value = values[column_index] if column_index < len(values) else ""
            fill(table.rows[row_index].cells[column_index], value, False, row_index % 2 == 0)
        prevent_row_split(table.rows[row_index])

    spacer = doc.add_paragraph()
    set_paragraph_spacing(spacer, after=2, line=0.7)
    set_run_font(spacer.add_run(""), size=Pt(3))


def add_callout(doc, lines: list[str], *, fill=BRAND_PALE, border=BRAND) -> None:
    content = [line.strip() for line in lines]
    while content and not content[-1]:
        content.pop()
    table = doc.add_table(rows=1, cols=1)
    table.alignment = WD_TABLE_ALIGNMENT.CENTER
    set_table_width(table)
    set_table_borders(table, color=LINE, size=4, inside=False)
    cell = table.cell(0, 0)
    set_cell_shading(cell, fill)
    set_cell_margins(cell, top=120, bottom=120, left=190, right=170)
    cell.vertical_alignment = WD_ALIGN_VERTICAL.TOP
    prevent_row_split(table.rows[0])
    cell.paragraphs[0]._p.getparent().remove(cell.paragraphs[0]._p)
    for index, line in enumerate(content):
        paragraph = cell.add_paragraph()
        set_paragraph_spacing(paragraph, after=2 if index < len(content) - 1 else 0, line=1.32)
        set_paragraph_left_border(paragraph, border, 22)
        add_rich_text(paragraph, line if line else " ", size=Pt(9.6), color=INK_SOFT)
    spacer = doc.add_paragraph()
    set_paragraph_spacing(spacer, after=2, line=0.7)
    set_run_font(spacer.add_run(""), size=Pt(2))


def add_figure(doc, image_path: Path, alt: str, width_inches: float) -> None:
    global FIG_COUNTER
    if not image_path.exists():
        add_body_paragraph(doc, f"[图片缺失：{image_path.name}]")
        return
    FIG_COUNTER += 1
    picture_paragraph = doc.add_paragraph()
    picture_paragraph.alignment = WD_ALIGN_PARAGRAPH.CENTER
    picture_paragraph.paragraph_format.space_before = Pt(5)
    picture_paragraph.paragraph_format.space_after = Pt(3)
    run = picture_paragraph.add_run()
    run.add_picture(str(image_path), width=Inches(width_inches))
    caption = doc.add_paragraph()
    caption.alignment = WD_ALIGN_PARAGRAPH.CENTER
    caption.paragraph_format.space_after = Pt(10)
    cap = caption.add_run(f"图 {FIG_COUNTER}  {strip_inline_markup(alt)}")
    set_run_font(cap, latin=LATIN_FONT, east_asia=CN_FONT, size=Pt(8), italic=True, color=MUTED)


def add_horizontal_rule(doc):
    # Markdown separators are intentionally represented by section whitespace.
    return


# ---------------------------------------------------------------------------
# Architecture illustration
# ---------------------------------------------------------------------------
def build_architecture_image() -> None:
    BUILD.mkdir(parents=True, exist_ok=True)
    width, height = 2400, 1040
    canvas = Image.new("RGB", (width, height), "#F7FAF7")
    draw = ImageDraw.Draw(canvas)

    regular = ImageFont.truetype(str(WINDOWS_FONT_REGULAR), 26)
    small = ImageFont.truetype(str(WINDOWS_FONT_REGULAR), 20)
    tiny = ImageFont.truetype(str(WINDOWS_FONT_REGULAR), 17)
    bold = ImageFont.truetype(str(WINDOWS_FONT_BOLD), 31)
    bold_small = ImageFont.truetype(str(WINDOWS_FONT_BOLD), 23)
    title_font = ImageFont.truetype(str(WINDOWS_FONT_BOLD), 42)

    # Header
    draw.text((90, 52), "端到端 CI/CD 流水线", font=title_font, fill="#0C2027")
    draw.text((92, 110), "从 Git Push 到公网 HTTPS，测试通过才会部署", font=small, fill="#6C7F84")
    draw.line((90, 154, width - 90, 154), fill="#D5E3DA", width=2)
    draw.text((91, 179), "CI · 持续集成", font=bold_small, fill="#0F766E")
    draw.text((91, 535), "CD · 持续部署", font=bold_small, fill="#2F668E")

    box_w, box_h = 485, 248
    xs = [80, 607, 1134, 1661]
    top_y = 224
    bottom_y = 585

    boxes = [
        # Row 1, left to right
        (xs[0], top_y, "01", "开发者 Push", ["提交进入 GitHub", "触发 main 分支流水线"]),
        (xs[1], top_y, "02", "CI：自动测试", ["gofmt · go vet · race", "76 项 HTTP 契约检查"]),
        (xs[2], top_y, "03", "Build：构建产物", ["CGO · linux/amd64", "gzip + SHA256 校验"]),
        (xs[3], top_y, "04", "GitHub Artifact", ["产物在 Job 间传递", "构建一次，原样部署"]),
        # Row 2, visually right to left
        (xs[3], bottom_y, "05", "CD：GitHub Runner", ["仅 main 分支", "读取 SSH Secret 部署"]),
        (xs[2], bottom_y, "06", "远端安全写入", ["固定 Host Key + KEX", "校验、替换、健康检查"]),
        (xs[1], bottom_y, "07", "LabBorrow 进程", ["绑定 127.0.0.1:8080", "失败自动回滚上一版"]),
        (xs[0], bottom_y, "08", "TryCloudflare", ["cloudflared Quick Tunnel", "公网 HTTPS 入口"]),
    ]

    fills = ["#FFFFFF", "#FFFFFF", "#FFFFFF", "#FFFFFF", "#FFFFFF", "#FFFFFF", "#FFFFFF", "#FFFFFF"]

    def wrap_lines(draw_obj, lines, font, max_width):
        wrapped = []
        for line in lines:
            current = ""
            for char in line:
                test = current + char
                if draw_obj.textlength(test, font=font) <= max_width:
                    current = test
                else:
                    if current:
                        wrapped.append(current)
                    current = char
            if current:
                wrapped.append(current)
        return wrapped

    for (x, y, number, heading, details), fill_color in zip(boxes, fills):
        shadow = [x + 7, y + 9, x + box_w + 7, y + box_h + 9]
        draw.rounded_rectangle(shadow, radius=26, fill="#E7EFE9")
        draw.rounded_rectangle([x, y, x + box_w, y + box_h], radius=26,
                               fill=fill_color, outline="#D9E5DD", width=2)
        badge_color = "#0F766E" if y == top_y else "#2F668E"
        draw.rounded_rectangle([x + 26, y + 25, x + 91, y + 75], radius=13, fill=badge_color)
        draw.text((x + 44, y + 35), number, font=bold_small, fill="#F4FFFB")
        draw.text((x + 112, y + 28), heading, font=bold, fill="#0C2027")
        wrapped = wrap_lines(draw, details, small, box_w - 58)
        yy = y + 104
        for line in wrapped:
            draw.text((x + 28, yy), line, font=small, fill="#607578")
            yy += 33

    arrow = "#0F766E"
    arrow_light = "#B8D8CA"

    # Row 1 arrows
    for left_x in xs[:3]:
        start_x = left_x + box_w + 6
        end_x = left_x + 527
        mid_y = top_y + box_h // 2
        draw.line((start_x, mid_y, end_x, mid_y), fill=arrow, width=5)
        draw.polygon([(end_x, mid_y), (end_x - 14, mid_y - 9), (end_x - 14, mid_y + 9)], fill=arrow)

    # Down arrow from Artifact to CD deploy
    mid_x = xs[3] + box_w // 2
    draw.line((mid_x, top_y + box_h + 8, mid_x, bottom_y - 20), fill=arrow_light, width=5)
    draw.polygon([(mid_x, bottom_y - 8), (mid_x - 10, bottom_y - 25), (mid_x + 10, bottom_y - 25)],
                 fill=arrow)

    # Row 2 arrows, right to left
    for right_x in xs[1:]:
        start_x = right_x - 8
        end_x = right_x - 69
        mid_y = bottom_y + box_h // 2
        draw.line((start_x, mid_y, end_x, mid_y), fill=arrow, width=5)
        draw.polygon([(end_x, mid_y), (end_x + 14, mid_y - 9), (end_x + 14, mid_y + 9)], fill=arrow)

    # Footer note
    draw.line((90, 929, width - 90, 929), fill="#D5E3DA", width=2)
    draw.text((91, 957), "任一测试失败：Build / Deploy 不执行", font=tiny, fill="#6C7F84")
    draw.text((width - 680, 957), "部署后：本机健康检查 + 公网 HTTPS 检查", font=tiny, fill="#6C7F84")

    canvas.save(ASSET_ARCH, "PNG")


# ---------------------------------------------------------------------------
# Document scaffold
# ---------------------------------------------------------------------------
def configure_styles(doc: Document) -> None:
    styles = doc.styles

    normal = styles["Normal"]
    normal.font.name = CN_FONT
    normal.font.size = Pt(10.5)
    normal.font.color.rgb = rgb(INK_SOFT)
    normal.paragraph_format.line_spacing = 1.35
    normal.paragraph_format.space_after = Pt(5)
    r_pr = normal.element.get_or_add_rPr()
    r_fonts = r_pr.find(qn("w:rFonts"))
    if r_fonts is None:
        r_fonts = OxmlElement("w:rFonts")
        r_pr.insert(0, r_fonts)
    r_fonts.set(qn("w:ascii"), LATIN_FONT)
    r_fonts.set(qn("w:hAnsi"), LATIN_FONT)
    r_fonts.set(qn("w:eastAsia"), CN_FONT)

    for name, size, color in (
        ("Heading 1", 19, BRAND_DEEP),
        ("Heading 2", 13, INK),
        ("Heading 3", 11.5, BRAND_DEEP),
    ):
        style = styles[name]
        style.font.name = CN_FONT
        style.font.size = Pt(size)
        style.font.bold = True
        style.font.color.rgb = rgb(color)
        r_pr = style.element.get_or_add_rPr()
        r_fonts = r_pr.find(qn("w:rFonts"))
        if r_fonts is None:
            r_fonts = OxmlElement("w:rFonts")
            r_pr.insert(0, r_fonts)
        r_fonts.set(qn("w:ascii"), LATIN_FONT)
        r_fonts.set(qn("w:hAnsi"), LATIN_FONT)
        r_fonts.set(qn("w:eastAsia"), CN_FONT)
        style.paragraph_format.keep_with_next = True

    for name in ("List Bullet", "List Number"):
        style = styles[name]
        style.font.name = CN_FONT
        style.font.size = Pt(10.5)
        r_pr = style.element.get_or_add_rPr()
        r_fonts = r_pr.find(qn("w:rFonts"))
        if r_fonts is None:
            r_fonts = OxmlElement("w:rFonts")
            r_pr.insert(0, r_fonts)
        r_fonts.set(qn("w:eastAsia"), CN_FONT)
        r_fonts.set(qn("w:ascii"), LATIN_FONT)


def setup_page(doc: Document) -> None:
    section = doc.sections[0]
    section.page_width = Cm(21.0)
    section.page_height = Cm(29.7)
    section.top_margin = Cm(2.0)
    section.bottom_margin = Cm(1.9)
    section.left_margin = Cm(2.3)
    section.right_margin = Cm(2.3)
    section.header_distance = Cm(0.9)
    section.footer_distance = Cm(0.9)
    section.different_first_page_header_footer = True

    # Header
    header = section.header
    p = header.paragraphs[0]
    p.paragraph_format.tab_stops.add_tab_stop(Cm(PAGE_WIDTH_CM), WD_TAB_ALIGNMENT.RIGHT)
    left = p.add_run("LabBorrow  ·  CI/CD 实战课程")
    set_run_font(left, size=Pt(8), color=MUTED, bold=True)
    p.add_run("\t")
    right = p.add_run("2026.11  ·  修订版")
    set_run_font(right, size=Pt(8), color=MUTED_LIGHT)
    set_paragraph_bottom_border(p, LINE_STRONG, 4, 5)

    # Footer
    footer = section.footer
    fp = footer.paragraphs[0]
    fp.alignment = WD_ALIGN_PARAGRAPH.CENTER
    run = fp.add_run("第 ")
    set_run_font(run, size=Pt(8), color=MUTED)
    add_field(fp, "PAGE", "1")
    run = fp.add_run(" 页  /  共 ")
    set_run_font(run, size=Pt(8), color=MUTED)
    add_field(fp, "NUMPAGES", "1")
    run = fp.add_run(" 页")
    set_run_font(run, size=Pt(8), color=MUTED)


def add_cover(doc: Document) -> None:
    # Top brand band
    table = doc.add_table(rows=1, cols=1)
    table.alignment = WD_TABLE_ALIGNMENT.CENTER
    set_table_width(table)
    remove_table_borders(table)
    cell = table.cell(0, 0)
    set_cell_shading(cell, "0C2027")
    set_cell_margins(cell, top=160, bottom=160, left=220, right=220)
    p = cell.paragraphs[0]
    set_paragraph_spacing(p, after=0, line=1.0)
    brand = p.add_run("LABBORROW")
    set_run_font(brand, size=Pt(15), color="79E0C4", bold=True)
    spacer = p.add_run("   /   ")
    set_run_font(spacer, size=Pt(10), color="6D9189")
    subtitle = p.add_run("教学材料 · CI/CD 实战")
    set_run_font(subtitle, size=Pt(10), color="D6ECE5")

    for _ in range(4):
        p = doc.add_paragraph()
        set_paragraph_spacing(p, after=0, line=1.0)
        set_run_font(p.add_run(""), size=Pt(8))

    p = doc.add_paragraph()
    set_paragraph_spacing(p, before=0, after=7, line=1.0)
    kicker = p.add_run("TEACHING MATERIAL / 2026")
    set_run_font(kicker, latin=LATIN_FONT, size=Pt(9), color=BRAND, bold=True)

    p = doc.add_paragraph()
    set_paragraph_spacing(p, before=0, after=4, line=1.0)
    title = p.add_run("CI/CD 实战")
    set_run_font(title, size=Pt(42), color=INK, bold=True)

    p = doc.add_paragraph()
    set_paragraph_spacing(p, before=0, after=11, line=1.08)
    title2 = p.add_run("从 Git Push 到公网访问")
    set_run_font(title2, size=Pt(25), color=BRAND_DEEP, bold=True)
    set_paragraph_bottom_border(p, BRAND, 12, 8)

    p = doc.add_paragraph()
    set_paragraph_spacing(p, before=6, after=6, line=1.65)
    lead = p.add_run(
        "用一条已经跑通的流水线，把 Go 项目从代码提交自动推进到测试、构建、SSH 部署，"
        "并通过 Cloudflare Quick Tunnel 获得公网 HTTPS 访问。"
    )
    set_run_font(lead, size=Pt(11), color=INK_SOFT)

    # Feature cards
    table = doc.add_table(rows=2, cols=2)
    set_table_width(table)
    remove_table_borders(table)
    set_table_borders(table, color=LINE, size=4)
    features = [
        ("01", "测试先于部署", "格式、vet、race、76 项 API 契约"),
        ("02", "构建一次，原样交付", "Linux amd64 + gzip + SHA256"),
        ("03", "部署可回滚", "PID 校验、健康检查、失败回滚"),
        ("04", "公网入口", "cloudflared Quick Tunnel · HTTPS"),
    ]
    for idx, (num, heading, detail) in enumerate(features):
        cell = table.cell(idx // 2, idx % 2)
        set_cell_shading(cell, "F8FAF7")
        set_cell_margins(cell, top=130, bottom=130, left=160, right=140)
        p = cell.paragraphs[0]
        set_paragraph_spacing(p, after=3, line=1.0)
        run = p.add_run(num)
        set_run_font(run, size=Pt(9), color=BRAND, bold=True)
        p2 = cell.add_paragraph()
        set_paragraph_spacing(p2, after=2, line=1.1)
        run = p2.add_run(heading)
        set_run_font(run, size=Pt(10.5), color=INK, bold=True)
        p3 = cell.add_paragraph()
        set_paragraph_spacing(p3, after=0, line=1.25)
        run = p3.add_run(detail)
        set_run_font(run, size=Pt(9), color=MUTED)

    p = doc.add_paragraph()
    set_paragraph_spacing(p, before=18, after=2, line=1.0)
    line1 = p.add_run("对应仓库  ")
    set_run_font(line1, size=Pt(8.5), color=MUTED, bold=True)
    line2 = p.add_run("github.com/fntsky/CICDDEMO")
    set_run_font(line2, size=Pt(9), color=BRAND_DEEP)

    p = doc.add_paragraph()
    set_paragraph_spacing(p, before=0, after=16, line=1.0)
    line1 = p.add_run("技术栈  ")
    set_run_font(line1, size=Pt(8.5), color=MUTED, bold=True)
    line2 = p.add_run("Go · SQLite · GitHub Actions · SSH · Cloudflare")
    set_run_font(line2, size=Pt(9), color=INK_SOFT)

    p = doc.add_paragraph()
    p.alignment = WD_ALIGN_PARAGRAPH.CENTER
    set_paragraph_spacing(p, before=18, after=0, line=1.0)
    quote = p.add_run("让每一次提交，都能安全、可验证地走到公网。")
    set_run_font(quote, size=Pt(9.5), color=MUTED_LIGHT, italic=True)

    doc.add_page_break()


def add_course_overview(doc: Document) -> None:
    header = doc.add_paragraph(style="Heading 1")
    set_paragraph_bottom_border(header, BRAND, 12, 7)
    header.paragraph_format.space_after = Pt(9)
    run = header.add_run("课程导览")
    set_run_font(run, size=Pt(19), bold=True, color=BRAND_DEEP)

    p = doc.add_paragraph()
    p.alignment = WD_ALIGN_PARAGRAPH.JUSTIFY
    set_paragraph_spacing(p, after=7, line=1.5)
    add_rich_text(
        p,
        "这是一份以真实仓库为样本的 CI/CD 课堂讲义。它不满足于展示一个 YAML 片段，"
        "而是把测试、构建、产物传递、SSH 部署、进程守护、健康检查与临时公网入口串成一条可运行的链路。",
        size=Pt(10.5),
    )

    table = doc.add_table(rows=4, cols=2)
    table.alignment = WD_TABLE_ALIGNMENT.CENTER
    set_table_width(table)
    set_table_borders(table, color=LINE, size=4)
    data = [
        ("文档版本", "v1.0 修订版 · 2026-11-28"),
        ("建议时长", "90 分钟（可拆为两次 45 分钟课程）"),
        ("适合对象", "已经会 Git、基础 Linux 和 Go 项目本地运行的开发者"),
        ("最终成果", "一次 push 自动完成测试、构建、SSH 部署，并获得 TryCloudflare 公网 HTTPS 地址"),
    ]
    for row_idx, (label, value) in enumerate(data):
        c0 = table.cell(row_idx, 0)
        c1 = table.cell(row_idx, 1)
        set_cell_width(c0, 3.0)
        set_cell_width(c1, 13.4)
        set_cell_shading(c0, "F2F8F5")
        set_cell_margins(c0, top=90, bottom=90, left=130, right=100)
        set_cell_margins(c1, top=90, bottom=90, left=130, right=100)
        p0 = c0.paragraphs[0]
        p1 = c1.paragraphs[0]
        set_paragraph_spacing(p0, after=0, line=1.25)
        set_paragraph_spacing(p1, after=0, line=1.25)
        r0 = p0.add_run(label)
        set_run_font(r0, size=Pt(9), color=BRAND_DEEP, bold=True)
        add_rich_text(p1, value, size=Pt(9.2))

    p = doc.add_paragraph()
    set_paragraph_spacing(p, after=2, line=1.0)
    h = p.add_run("你将学到")
    set_run_font(h, size=Pt(12), color=INK, bold=True)

    bullets = [
        "写出有依赖关系、最小权限、只在 main 分支部署的 GitHub Actions 工作流。",
        "用临时 SQLite 启动真实服务，并把 HTTP 契约测试纳入 CI。",
        "理解 Artifact 的意义：测试过的产物与最终上线的产物必须是同一个。",
        "用 SSH Secret、固定 Host Key、超时与 SHA256 校验完成可审计的自动部署。",
        "用 Cloudflare Quick Tunnel 绕过不可用的入站 Web 端口，获得临时 HTTPS 地址。",
        "识别并处理真实工程故障：KEX 卡顿、跨地域慢传输、锁被继承、临时 URL 失效。",
    ]
    for item in bullets:
        add_bullet(doc, item)

    p = doc.add_paragraph()
    set_paragraph_spacing(p, before=8, after=2, line=1.0)
    h = p.add_run("阅读路径")
    set_run_font(h, size=Pt(12), color=INK, bold=True)
    steps = [
        ("00–02", "先看改写说明、CI/CD 概念和最终架构，建立全局图。"),
        ("03–05", "本地验证项目，理解 CI 的测试与构建职责。"),
        ("06–08", "进入 CD：Secret、SSH、远端部署和 TryCloudflare。"),
        ("09–12", "按实验跑完整链路，再用故障记录与安全清单复盘。"),
        ("13–15", "选择扩展方向，检查授课准备清单与参考资料。"),
    ]
    for idx, (label, desc) in enumerate(steps, start=1):
        paragraph = doc.add_paragraph()
        paragraph.paragraph_format.left_indent = Cm(1.35)
        paragraph.paragraph_format.first_line_indent = Cm(-1.35)
        set_paragraph_spacing(paragraph, after=3, line=1.3)
        run = paragraph.add_run(f"{idx:02d}   ")
        set_run_font(run, size=Pt(9), color=BRAND, bold=True)
        run = paragraph.add_run(f"{label}  ")
        set_run_font(run, size=Pt(9.5), color=INK, bold=True)
        add_rich_text(paragraph, desc, size=Pt(9.5))

    add_callout(
        doc,
        [
            "**课堂演示地址如何获取？** 部署成功后，打开 GitHub Actions 最新一次 "
            "**Deploy to production** 运行的 Summary，或在部署机上执行 "
            "`cat ~/labborrow/TRYCLOUDFLARE_URL`。TryCloudflare 是临时入口，URL 可能随隧道重启而变化。",
        ],
    )

    doc.add_page_break()


def add_toc(doc: Document, sections: list[str]) -> None:
    paragraph = doc.add_paragraph(style="Heading 1")
    set_paragraph_bottom_border(paragraph, BRAND, 12, 7)
    paragraph.paragraph_format.space_after = Pt(8)
    run = paragraph.add_run("目录")
    set_run_font(run, size=Pt(19), bold=True, color=BRAND_DEEP)

    p = doc.add_paragraph()
    set_paragraph_spacing(p, after=10, line=1.2)
    note = p.add_run("章节标题在 Word 导航窗格中可直接跳转；页码见页脚。")
    set_run_font(note, size=Pt(8.5), color=MUTED_LIGHT, italic=True)

    rows = (len(sections) + 1) // 2
    table = doc.add_table(rows=rows, cols=2)
    set_table_width(table)
    remove_table_borders(table)
    for idx, title in enumerate(sections):
        row = idx % rows
        col = 0 if idx < rows else 1
        cell = table.cell(row, col)
        set_cell_width(cell, PAGE_WIDTH_CM / 2)
        set_cell_margins(cell, top=85, bottom=85, left=70, right=80)
        p = cell.paragraphs[0]
        set_paragraph_spacing(p, after=0, line=1.25)
        number, _, name = title.partition(" ")
        run = p.add_run(number)
        set_run_font(run, size=Pt(9), color=BRAND, bold=True)
        run = p.add_run("  ")
        set_run_font(run, size=Pt(9))
        run = p.add_run(name if name else title)
        set_run_font(run, size=Pt(9.3), color=INK_SOFT)

    note = doc.add_paragraph()
    set_paragraph_spacing(note, before=15, after=0, line=1.4)
    add_rich_text(
        note,
        "建议先通读 0–2 节建立架构感，再按 5–8 节跟做；讲师可直接取用 9–12 节的实验和验收清单。",
        size=Pt(9),
        color=MUTED,
    )

    doc.add_page_break()


def add_appendix(doc: Document) -> None:
    heading = doc.add_heading("附录 A  常用命令速查", level=1)
    heading.paragraph_format.page_break_before = True
    # add_heading built a standard Heading 1; make its appearance consistent
    for run in heading.runs:
        set_run_font(run, size=Pt(19), bold=True, color=BRAND_DEEP)
    set_paragraph_bottom_border(heading, BRAND, 12, 7)

    p = doc.add_paragraph()
    set_paragraph_spacing(p, after=6, line=1.35)
    add_rich_text(p, "以下命令均适用于本项目仓库；请将示例占位符替换成自己的环境。", size=Pt(9.5))

    commands = [
        ("本地构建", "make build"),
        ("本地测试", "CGO_ENABLED=1 go test -race ./..."),
        ("HTTP 契约验收", "./scripts/acceptance.sh"),
        ("触发部署", "git push origin main"),
        ("手动触发流水线", "gh workflow run ci-cd.yml --ref main"),
        ("查看运行状态", "gh run list --repo fntsky/CICDDEMO"),
        ("读取公网地址", "ssh <user>@<server> 'cat ~/labborrow/TRYCLOUDFLARE_URL'"),
        ("查看应用日志", "ssh <user>@<server> 'tail -n 100 ~/labborrow/logs/server.log'"),
        ("查看隧道日志", "ssh <user>@<server> 'tail -n 100 ~/labborrow/logs/cloudflared.log'"),
        ("停止进程", "ssh <user>@<server> 'kill $(cat ~/labborrow/labborrow.pid) $(cat ~/labborrow/cloudflared.pid)'"),
    ]
    table = doc.add_table(rows=len(commands), cols=2)
    set_table_width(table)
    set_table_borders(table, color=LINE, size=4)
    for row_idx, (label, command) in enumerate(commands):
        c0, c1 = table.cell(row_idx, 0), table.cell(row_idx, 1)
        set_cell_width(c0, 3.8)
        set_cell_width(c1, 12.6)
        set_cell_shading(c0, "F8FAF7" if row_idx % 2 else WHITE)
        set_cell_shading(c1, "F8FAF7" if row_idx % 2 else WHITE)
        set_cell_margins(c0, top=90, bottom=90, left=120, right=100)
        set_cell_margins(c1, top=90, bottom=90, left=120, right=100)
        p0, p1 = c0.paragraphs[0], c1.paragraphs[0]
        set_paragraph_spacing(p0, after=0, line=1.2)
        set_paragraph_spacing(p1, after=0, line=1.2)
        r0 = p0.add_run(label)
        set_run_font(r0, size=Pt(9), color=INK, bold=True)
        r1 = p1.add_run(command)
        set_run_font(r1, latin=MONO_FONT, east_asia=CN_FONT, size=Pt(8.2), color=BRAND_DEEP)

    p = doc.add_paragraph()
    set_paragraph_spacing(p, before=12, after=3, line=1.0)
    h = p.add_run("验证快照")
    set_run_font(h, size=Pt(12), color=INK, bold=True)

    add_callout(
        doc,
        [
            "验证日期：2026-11-28。CI：格式检查、`go vet`、`go test -race`、76 项 HTTP 契约检查全部通过。"
            "CD：GitHub-hosted Runner 经 SSH 部署成功；应用仅监听回环地址；TryCloudflare 公网 HTTPS 健康检查通过。",
        ],
    )

    p = doc.add_paragraph()
    p.alignment = WD_ALIGN_PARAGRAPH.CENTER
    set_paragraph_spacing(p, before=16, after=0, line=1.4)
    add_rich_text(p, "—  文档结束  —", size=Pt(9), color=MUTED_LIGHT)


# ---------------------------------------------------------------------------
# Markdown parsing
# ---------------------------------------------------------------------------
def parse_markdown(doc: Document, lines: list[str]) -> list[str]:
    sections: list[str] = []
    idx = 0
    # Skip the top H1: the cover already displays it.
    while idx < len(lines) and not lines[idx].startswith("## "):
        idx += 1

    # Separate pass: collect section headings for the TOC.
    for line in lines:
        if line.startswith("## "):
            sections.append(strip_inline_markup(line[3:]).strip())

    # Typewriter content before the first H2 (the revision callout and cover image)
    # is rendered at the beginning of the body.
    lines_before_first_h2 = lines[:idx]
    # Remove H1 line and its immediately following title-like blank.
    body = []
    skipping_h1 = True
    for line in lines_before_first_h2:
        if skipping_h1 and line.startswith("# "):
            skipping_h1 = False
            continue
        body.append(line)
    lines = body + lines[idx:]

    image_path_for = lambda rel: (DOCS / rel).resolve()
    first_chapter = True
    i = 0
    while i < len(lines):
        line = lines[i]
        stripped = line.strip()

        if not stripped:
            i += 1
            continue

        if stripped == "---":
            i += 1
            continue

        if stripped.startswith("## "):
            title = strip_inline_markup(stripped[3:]).strip()
            add_heading(doc, title, 1, page_break=True)
            first_chapter = False
            i += 1
            continue

        if stripped.startswith("#### "):
            title = strip_inline_markup(stripped[5:]).strip()
            add_heading(doc, title, 3)
            i += 1
            continue

        if stripped.startswith("### "):
            title = strip_inline_markup(stripped[4:]).strip()
            add_heading(doc, title, 2)
            i += 1
            continue

        if stripped.startswith(">") and not stripped.startswith(">>"):
            quote_lines = []
            while i < len(lines) and lines[i].strip().startswith(">"):
                q = lines[i].strip()[1:]
                if q.startswith(" "):
                    q = q[1:]
                quote_lines.append(q)
                i += 1
            add_callout(doc, quote_lines)
            continue

        if stripped.startswith("```"):
            language = stripped[3:].strip()
            i += 1
            code_lines = []
            while i < len(lines) and not lines[i].strip().startswith("```"):
                code_lines.append(lines[i])
                i += 1
            if i < len(lines):
                i += 1  # closing fence
            code = "\n".join(code_lines)
            if language.lower() == "mermaid" or code.lstrip().startswith(("flowchart", "graph ", "sequenceDiagram")):
                add_figure(doc, ASSET_ARCH, "端到端 CI/CD 架构：测试通过后才构建和部署，云端隧道提供 HTTPS 入口", 6.35)
            else:
                add_code_block(doc, code, language)
            continue

        if stripped.startswith("|"):
            table_lines = []
            while i < len(lines) and lines[i].strip().startswith("|"):
                table_lines.append(lines[i].strip())
                i += 1
            parsed = []
            for row_line in table_lines:
                cells = [c.strip() for c in row_line.strip("|").split("|")]
                if all(re.fullmatch(r":?-{3,}:?", c) for c in cells if c):
                    continue
                parsed.append(cells)
            if not parsed:
                continue
            header = parsed[0]
            rows = parsed[1:]
            add_table(doc, header, rows)
            continue

        image_match = re.match(r"!\[([^\]]*)\]\(([^)]+)\)", stripped)
        if image_match:
            alt, rel = image_match.groups()
            width = 2.55 if "mobile" in rel else 6.35
            add_figure(doc, image_path_for(rel), alt, width)
            i += 1
            continue

        list_match = re.match(r"^[-*]\s+(.*)$", stripped)
        if list_match:
            add_bullet(doc, list_match.group(1))
            i += 1
            continue

        numbered_match = re.match(r"^(\d+)\.\s+(.*)$", stripped)
        if numbered_match:
            add_numbered(doc, numbered_match.group(1), numbered_match.group(2))
            i += 1
            continue

        # Gather a plain paragraph: consecutive non-structural lines.
        start_index = i
        paragraph_lines = []
        while i < len(lines):
            candidate = lines[i].rstrip()
            candidate_stripped = candidate.strip()
            if not candidate_stripped:
                break
            if (
                candidate_stripped.startswith("#")
                or candidate_stripped.startswith(">")
                or candidate_stripped.startswith("```")
                or candidate_stripped.startswith("|")
                or candidate_stripped == "---"
                or re.match(r"^[-*]\s+", candidate_stripped)
                or re.match(r"^\d+\.\s+", candidate_stripped)
                or re.match(r"!\[[^\]]*\]\([^)]+\)", candidate_stripped)
            ):
                break
            paragraph_lines.append(candidate_stripped)
            i += 1

        text = ""
        for chunk in paragraph_lines:
            if not text:
                text = chunk
            else:
                separator = " " if (text[-1:].isascii() and text[-1:].isalnum()
                                     and chunk[:1].isascii() and chunk[:1].isalnum()) else ""
                text += separator + chunk
        if text:
            add_body_paragraph(doc, text)
        if i == start_index:
            # Defensive guard: never let an unsupported Markdown construct
            # trap the parser in a loop.
            i += 1

    return sections


# ---------------------------------------------------------------------------
# Main
# ---------------------------------------------------------------------------
def main() -> None:
    if not SOURCE.exists():
        raise SystemExit(f"source markdown not found: {SOURCE}")

    BUILD.mkdir(parents=True, exist_ok=True)
    build_architecture_image()

    markdown_lines = SOURCE.read_text(encoding="utf-8").splitlines()
    sections = [strip_inline_markup(line[3:]).strip() for line in markdown_lines if line.startswith("## ")]

    doc = Document()
    configure_styles(doc)
    setup_page(doc)

    props = doc.core_properties
    props.title = "CI/CD 实战：从 Git Push 到公网访问"
    props.subject = "基于 Go、GitHub Actions、SSH 与 Cloudflare Quick Tunnel 的 CI/CD 教学文档"
    props.author = "LabBorrow 教学材料"
    props.keywords = "CI/CD, GitHub Actions, Go, SQLite, SSH, Cloudflare Tunnel, TryCloudflare"
    props.comments = "由 docs/ci-cd-course.md 生成，含实操验证与课程实验。"

    add_cover(doc)
    add_course_overview(doc)
    add_toc(doc, sections + ["A  常用命令速查"])
    parse_markdown(doc, markdown_lines)
    add_appendix(doc)

    doc.save(OUT_DOCX)
    print(f"WROTE {OUT_DOCX}")
    print(f"WROTE {ASSET_ARCH}")
    print(f"FIGURES {FIG_COUNTER}")
    print(f"SECTIONS {len(sections)}")


if __name__ == "__main__":
    main()
