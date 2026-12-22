package domain

import "errors"

var ErrMultipleIdentitySources = errors.New("identity drift supports only one identity source system")
