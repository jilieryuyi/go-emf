package emf

import "errors"

var (
	ErrNotEMF     = errors.New("emf: not an enhanced metafile")
	ErrInvalidEMF = errors.New("emf: invalid metafile header")
)
