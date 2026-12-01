package service

import "errors"

var (
	ErrNotFound       = errors.New("resource not found")
	ErrConflict       = errors.New("conflict: article already in section")
	ErrBadRequest     = errors.New("bad request")
	ErrNoBriefing     = errors.New("briefing has not been generated yet")
	ErrNoArticles     = errors.New("no articles selected")
	ErrUnknownArticle = errors.New("unknown article id")
)
