import json
import os
import sys

import coreidml


def main() -> None:
    if len(sys.argv) < 3:
        raise SystemExit("usage: idml_to_pdf.py <input.idml> <output.pdf> [font-dirs]")

    source, target = sys.argv[1], sys.argv[2]
    font_dirs = []
    if len(sys.argv) > 3 and sys.argv[3]:
        font_dirs = [p for p in sys.argv[3].split(os.pathsep) if p]

    options = {"fontDirectories": font_dirs} if font_dirs else {}
    doc = coreidml.Document.open(source)
    try:
        report = doc.export_pdf(target, options)
    finally:
        doc.close()

    missing_fonts = report.get("missingFonts") or []
    missing_images = report.get("missingImages") or []
    overset = report.get("oversetStories") or []
    print(json.dumps({
        "pages": report.get("pageCount", 0),
        "missing_fonts": len(missing_fonts),
        "missing_images": missing_images,
        "overset": len(overset),
    }))


if __name__ == "__main__":
    main()
