package domain

import "github.com/microcosm-cc/bluemonday"

// Policy is the strict HTML policy for user-entered plain text: aliases, tags
// and similar fields that must not carry markup.
var Policy = bluemonday.StrictPolicy()
