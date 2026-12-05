#!/bin/sh
D="$(cd "$(dirname "$0")" && pwd)"
CFG="$D/config.json"
if [ ! -f /tmp/mr-voice.disabled ] && ! grep -q '"voiceEnabled"[[:space:]]*:[[:space:]]*false' "$CFG" 2>/dev/null; then
  sh "$D/voice-start.sh" </dev/null >/dev/null 2>&1 &
fi
luna-send -n 1 -f luna://com.magicremote.bridge.service/bootInit '{}' </dev/null >/dev/null 2>&1 &
exit 0
