#!/bin/sh
# Generate the rig's library into dev/media with the ffmpeg inside the pinned
# Stash image. Deterministic: the same bytes, hence the same hashes, every run.
# What each file is for is in docs/testing.md.
set -eu
cd "$(dirname "$0")"
IMAGE=$(sed -n 's/^ *image: *//p' docker-compose.yml)
rm -rf media
mkdir -p media/gallery-folder media/images
ff() {
	docker run --rm -u "$(id -u):$(id -g)" -v "$PWD/media:/out" -w /out \
		--entrypoint ffmpeg "$IMAGE" -hide_banner -loglevel error -y "$@"
}
BITEXACT="-fflags +bitexact -flags +bitexact -map_metadata -1"
ENCODE="$BITEXACT -c:v libx264 -preset ultrafast -pix_fmt yuv420p -g 10"

# One scene holding two files: identical bytes, identical oshash.
ff -f lavfi -i testsrc=size=160x120:rate=10:duration=2 $ENCODE multifile-take1.mp4
cp media/multifile-take1.mp4 media/multifile-take2.mp4

# Two scenes, same frames, different container: a phash duplicate pair.
ff -f lavfi -i mandelbrot=size=160x120:rate=10 -t 2 $ENCODE dupe-source.mp4
ff -i dupe-source.mp4 $BITEXACT -c copy dupe-remux.mkv

# A scene with an English caption sidecar and a funscript beside it.
ff -f lavfi -i smptebars=size=160x120:rate=10:duration=3 $ENCODE captioned.mp4
printf '1\n00:00:00,000 --> 00:00:02,000\nstash-go rig caption\n' >media/captioned.en.srt
printf '{"actions":[{"at":0,"pos":0},{"at":1000,"pos":100},{"at":2000,"pos":0}]}' >media/captioned.funscript

# A wider clip, so resolution and duration filters have something to tell apart.
ff -f lavfi -i testsrc2=size=1280x720:rate=10:duration=5 $ENCODE wide-720p.mp4

# Loose images, a folder gallery and a zip gallery.
for i in 1 2; do ff -f lavfi -i "color=c=0x$((i * 3))08040:size=64x48" -frames:v 1 "images/image-$i.png"; done
for i in 1 2 3; do ff -f lavfi -i "testsrc=size=96x64:duration=1,select=eq(n\,$i)" -frames:v 1 "gallery-folder/page-$i.jpg"; done
# Zipped images of their own: identical bytes would make one image of two files.
mkdir -p media/zipsrc
for i in 1 2; do ff -f lavfi -i "color=c=0x40$((i * 3))080:size=64x48" -frames:v 1 "zipsrc/zipped-$i.png"; done
python3 -I - <<'PY'
import zipfile
with zipfile.ZipFile("media/gallery-zip.zip", "w", zipfile.ZIP_STORED) as z:
    for i in (1, 2):
        info = zipfile.ZipInfo(f"zipped-{i}.png", date_time=(2026, 1, 1, 0, 0, 0))
        z.writestr(info, open(f"media/zipsrc/zipped-{i}.png", "rb").read())
PY
rm -rf media/zipsrc

if [ "$(stat -c %s media/dupe-source.mp4)" = "$(stat -c %s media/dupe-remux.mkv)" ]; then
	echo "make-media: remux is the same size as its source; the oshash would collide" >&2
	exit 1
fi
ls -lR media
