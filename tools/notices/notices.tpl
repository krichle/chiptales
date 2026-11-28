{{ range . }}@@MODULE {{ .Name }}{{ if ne .Version "Unknown" }} {{ .Version }}{{ end }}
License: {{ .LicenseName }}
--------------------------------------------------------------------------------
{{ if .LicenseText }}{{ .LicenseText }}{{ else }}No license file is included in this module; see the notes at the end of this file.
{{ end }}{{ end }}
