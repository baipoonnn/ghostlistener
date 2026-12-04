# Starts a silent PulseAudio sink, then Soloist. Its API key is stored in /data
# once with `soloist setup-api-key --data-dir /data`, never on the command line.
set -e
# A restarted container keeps the old PulseAudio pid file, so clear it first.
rm -rf /tmp/pulse-* "$HOME"/.config/pulse/*-runtime
pulseaudio --daemonize=yes --exit-idle-time=-1 --disallow-exit
sleep 1
pactl load-module module-null-sink sink_name=nullsink >/dev/null
pactl set-default-sink nullsink
exec soloist --device-name "${SOLOIST_DEVICE_NAME:-ghostlistener}" --ws 127.0.0.1:3679 --data-dir /data "$@"
