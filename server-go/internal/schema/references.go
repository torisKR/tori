package schema

import "github.com/yetone/alma/server-go/internal/torischema"

// Retain the old migration constants' exact SQL bytes and call order while
// the independent fresh plan uses the same single literal source.
const (
	temporalIndexMigration = torischema.TemporalIndexMigration
	timeCluesMigration     = torischema.TimeCluesMigration
	teamTimeCluesMigration = torischema.TeamTimeCluesMigration
)
