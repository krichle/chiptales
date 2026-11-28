#!/bin/sh
# Run by Terminal for chiptales.app. CHIPTALES_WINDOW=1 starts the
# interactive mode, which keeps the window open until you type exit.
CHIPTALES_WINDOW=1 exec "$(dirname "$0")/../MacOS/chiptales"
