package migrations

import _ "embed"

//go:embed 001_initial.sql
var Initial string

//go:embed 002_sample_detail.sql
var SampleDetail string

const CurrentVersion = 2
