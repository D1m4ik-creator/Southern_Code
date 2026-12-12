#!/bin/sh
set -eu
# djvutxt omits pages with no text, including the cover of this handbook.
pages=$(djvused handbook.djvu -e n)
page=1
while [ "$page" -le "$pages" ]; do
    if [ "$page" -gt 1 ]; then printf '\014'; fi
    djvutxt --page="$page" handbook.djvu > page.tmp
    tr -d '\014' < page.tmp
    page=$((page+1))
done > handbook.tmp
rm -f page.tmp
antiword -m UTF-8.txt capabilities.doc > capabilities.tmp
test -s handbook.tmp && test -s capabilities.tmp
mv handbook.tmp handbook.txt
mv capabilities.tmp capabilities.txt
