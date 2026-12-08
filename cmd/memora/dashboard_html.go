package main

import _ "embed"

//go:embed ui/index.html
var dashboardHTML string

//go:embed ui/styles.css
var embeddedUIStylesCSS []byte

//go:embed ui/i18n.js
var embeddedUII18NJS []byte

//go:embed ui/app.js
var embeddedUIAppJS []byte
