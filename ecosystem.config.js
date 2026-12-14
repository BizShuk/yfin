// ecosystem.config.js — yfin raw cache maintenance, applied on liva.
//
// liva holds the authoritative raw cache that Stock reads
// (~/.config/stock/data/raw). This weekly task gzips exchange daily sheets
// (twse/*, tpex/*) whose file date is older than 365 days into .json.gz;
// yfin reads an archived file in place of a missing .json, so no reader has
// to change. yahoo/bars, news and foundation artifacts stay plain until the
// retention plan adds them (Stock docs/specs/2026-12-13-raw-data-retention.md).
//
// pm2 here is the Go/goja build: no require/__dirname/process, args must be a
// []string. `sh -c` expands $HOME because paths cannot be computed here.
//
// Prerequisite on liva: `go install github.com/bizshuk/yfin@<version>` puts
// yfin at ~/.local/go/bin/yfin.
//
// Register (on liva):  pm2 apply ecosystem.config.js
// Rehearse:            yfin cache archive --raw-dir ~/.config/stock/data/raw --older-than 365d --dir twse --dir tpex --dry-run
// Run now:             pm2 task restart "Service:Yfin Raw Archive - Weekly" --wait
module.exports = {
    apps: [
        {
            name: "Yfin Raw Archive - Weekly",
            namespace: "Service",
            script: "/bin/sh",
            args: ["-c", "exec \"$HOME/.local/go/bin/yfin\" cache archive --raw-dir \"$HOME/.config/stock/data/raw\" --older-than 365d --dir twse --dir tpex"],
            cron: "17 3 * * 0",
            max_restarts: 1
        }
    ]
};
