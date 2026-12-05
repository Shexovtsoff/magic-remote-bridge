#!/bin/sh
D="$(cd "$(dirname "$0")" && pwd)"
rm -f /tmp/mr-voice.disabled
chmod 755 "$D/voiceconductor-stub" "$D/voice-start.sh" "$D/voice-loop.sh" "$D/voice-stop.sh" 2>/dev/null

if ! grep -q " /usr/sbin/voiceconductor " /proc/mounts; then
  mount --bind "$D/voiceconductor-stub" /usr/sbin/voiceconductor && touch /tmp/mr-voice.mounted
fi

systemctl stop voiceconductor.service 2>/dev/null
n=0
while pidof voiceconductor >/dev/null 2>&1 && [ "$n" -lt 10 ]; do
  sleep 1
  n=$((n + 1))
done
p=$(pidof voiceconductor 2>/dev/null)
[ -n "$p" ] && kill $p 2>/dev/null

systemctl start voiceinput.service 2>/dev/null

if [ -f /tmp/mr-voice.loop.pid ] && kill -0 "$(cat /tmp/mr-voice.loop.pid 2>/dev/null)" 2>/dev/null; then
  exit 0
fi
sh "$D/voice-loop.sh" </dev/null >/dev/null 2>&1 &
echo $! > /tmp/mr-voice.loop.pid
exit 0
