package main

import (
	_ "embed"
	"html/template"
	"net/http"
	"strings"
)

//go:embed CHANGELOG.md
var changes string

var notesPage = template.Must(template.New("notes").Funcs(template.FuncMap{
	"prefix": strings.HasPrefix, "trim": strings.TrimPrefix,
}).Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>TAKT / What's new</title><link rel="stylesheet" href="/theme.css">
<style>
body{background:var(--base);color:var(--text);max-width:71ch;margin:9vh auto;padding:0 6vw 10vh;font:16px/1.65 monospace}
h1,h2{font-weight:normal;letter-spacing:.06em}
h1{font-size:1.55em} h2{color:var(--hot);font-size:1em;border-top:1px solid var(--border);padding-top:1.25em;margin:3.5em 0 1.5em}
p{margin:1em 0 1em;text-indent:-1em} p::before{content:'› ';color:var(--accent)}
</style></head><body>
{{range .}}{{if prefix . "# "}}<h1>{{trim . "# "}}</h1>
{{else if prefix . "## "}}<h2>[ {{trim . "## "}} ]</h2>
{{else if prefix . "- "}}<p>{{trim . "- "}}</p>{{end}}{{end}}
</body></html>`))

func serveChanges(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	notesPage.Execute(w, strings.Split(changes, "\n"))
}
