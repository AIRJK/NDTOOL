"""Produce a reviewable source archive, excluding generated/developer data."""
from pathlib import Path
from zipfile import ZipFile, ZIP_DEFLATED

root = Path(__file__).resolve().parents[1]
archive = root / 'dist' / 'NDTOOL-1.0.0-source.zip'
excluded = {'.git', '.qa', '.wails', '.build-tools', 'node_modules', 'dist', 'bin', '__pycache__'}
with ZipFile(archive, 'w', compression=ZIP_DEFLATED, compresslevel=6) as z:
    for item in root.rglob('*'):
        rel = item.relative_to(root)
        if not item.is_file() or any(part in excluded for part in rel.parts):
            continue
        if item.suffix.lower() in {'.exe', '.syso'}:
            continue
        z.write(item, 'NDTOOL/' + rel.as_posix())
    z.writestr('NDTOOL/tools/README.txt', '将便携发布包中的 tools/ffmpeg.exe 和 tools/ffprobe.exe 复制至本目录后执行 scripts/build.ps1。\n')
with ZipFile(archive) as z:
    error = z.testzip()
    if error:
        raise RuntimeError(error)
print(f'{archive} ({archive.stat().st_size} bytes)')
