#!/bin/sh
# A missing or old handoff must never get in the way of the agent, so always exit 0.
"$(dirname "$0")/handoff.sh" hook && exit 0
if [ "$1" = start ]; then
  echo '{"systemMessage":"The Handoff plugin needs Handoff 0.6.0 or later. Run: handoff update. To install it, see https://github.com/aynaash/handoff#install"}'
fi
exit 0
