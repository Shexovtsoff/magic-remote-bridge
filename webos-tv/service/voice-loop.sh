#!/bin/sh
D="$(cd "$(dirname "$0")" && pwd)"
LOG=/tmp/mr-voice.log
while [ ! -e /tmp/mr-voice.disabled ]; do
  if [ -f "$LOG" ] && [ "$(wc -c < "$LOG" 2>/dev/null || echo 0)" -gt 262144 ]; then
    mv -f "$LOG" "$LOG.1" 2>/dev/null
  fi
  NODE_PATH=/usr/lib/nodejs /usr/bin/node "$D/voice-daemon.js" >> "$LOG" 2>&1
  [ -e /tmp/mr-voice.disabled ] && break
  sleep 2
done
