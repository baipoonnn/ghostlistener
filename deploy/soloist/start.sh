# Runs Soloist with a silent PulseAudio sink.
#
# Soloist is not in the image, because Spotify doesn't allow redistributing it.
# This script downloads it from Spotify's CDN into /data/bin on first start and
# checks for a newer build once a day. Each build stops working 89 days after
# Spotify made it, so a newer build replaces the running one: Soloist is stopped,
# the container exits, and the restart policy starts it on the new build.
#
# The API key comes from SOLOIST_API_KEY and is stored in /data on every start,
# so a new key in compose.yaml applies after a restart. `setup-key` stores one
# typed in by hand instead. Either way it goes in on stdin, never on the command
# line, where other processes could read it.
set -e

URL=https://soloist-builds.spotifycdn.com/soloist_release_x86_64.tar.gz
BIN=/data/bin/soloist
TGZ=/data/bin/soloist.tgz

# fetch installs Spotify's latest build. It fails when there is nothing newer.
fetch() {
	mkdir -p /data/bin
	if [ -f "$TGZ" ]; then
		code=$(curl -sS -L -R -z "$TGZ" -o "$TGZ.new" -w '%{http_code}' "$URL") || return 1
	else
		code=$(curl -sS -L -R -o "$TGZ.new" -w '%{http_code}' "$URL") || return 1
	fi
	if [ "$code" != 200 ] || cmp -s "$TGZ.new" "$TGZ"; then
		rm -f "$TGZ.new"
		return 1
	fi
	tmp=$(mktemp -d)
	if tar -xzf "$TGZ.new" -C "$tmp" && install -m 755 "$tmp/soloist" "$BIN.new" && mv "$BIN.new" "$BIN"; then
		mv "$TGZ.new" "$TGZ"
		rm -rf "$tmp"
		echo "start.sh: installed the latest Soloist build from Spotify's CDN"
		return 0
	fi
	rm -rf "$tmp" "$TGZ.new"
	return 1
}

# A failed download is fine as long as an older build is there.
fetch || [ -x "$BIN" ] || { echo "start.sh: could not download Soloist" >&2; exit 1; }

if [ "$1" = setup-key ]; then
	exec "$BIN" setup-api-key --data-dir /data
fi

if [ -n "$SOLOIST_API_KEY" ]; then
	printf '%s
' "$SOLOIST_API_KEY" | "$BIN" setup-api-key --data-dir /data >/dev/null
	unset SOLOIST_API_KEY
fi
if [ ! -f /data/credentials/api_key ]; then
	echo "start.sh: no Soloist API key: set SOLOIST_API_KEY (see the README)" >&2
	exit 1
fi

# A restarted container keeps the old PulseAudio pid file, so clear it first.
rm -rf /tmp/pulse-* "$HOME"/.config/pulse/*-runtime
pulseaudio --daemonize=yes --exit-idle-time=-1 --disallow-exit
sleep 1
pactl load-module module-null-sink sink_name=nullsink >/dev/null
pactl set-default-sink nullsink

"$BIN" --device-name "${SOLOIST_DEVICE_NAME:-ghostlistener}" --ws 127.0.0.1:3679 --data-dir /data "$@" &
pid=$!
trap 'kill -TERM "$pid" 2>/dev/null' TERM INT

# Once a day, look for a newer build and restart onto it.
(
	while sleep 86400; do
		if fetch; then
			kill -TERM "$pid"
			break
		fi
	done
) &

wait "$pid" || true
wait "$pid" 2>/dev/null || true
