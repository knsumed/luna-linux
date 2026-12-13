#!/bin/bash
# Usage: tools/shot.sh nom "touches tmux..."   -> screenshots/nom.png
# Lance l'installeur en mode démo dans tmux, envoie les touches, capture l'écran.
set -e
cd "$(dirname "$0")/.."
name=$1; shift
S=luna_shot_$$
tmux new-session -d -s $S -x ${COLS:-96} -y ${ROWS:-30} "TERM=tmux-256color COLORTERM=truecolor ./luna-install --demo"
sleep 0.6
for k in "$@"; do
  if [[ $k == sleep* ]]; then sleep "${k#sleep}"; else tmux send-keys -t $S "$k"; sleep 0.15; fi
done
sleep 0.4
tmp=$(mktemp -d)
tmux capture-pane -t $S -e -p -N | python3 tools/ansi2html.py > $tmp/p.html
tmux kill-session -t $S
NODE_PATH=$(npm root -g) node tools/shot.js $tmp/p.html "$PWD/screenshots/$name.png"
rm -rf $tmp
echo "screenshots/$name.png"
