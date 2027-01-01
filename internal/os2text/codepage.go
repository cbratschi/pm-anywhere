// Package os2text defines the character mappings shared by OS/2 guests
// and the host text, keyboard and font adapters.
package os2text

import "golang.org/x/text/encoding/charmap"

// Page850 is the multilingual page reported as 850 on Euro-enabled Warp.
// IBM kept the original ID and replaced dotless i at 0xd5 with the Euro
// sign. The resulting table is also registered as code page 858.
// https://www.unicode.org/mail-arch/unicode-ml/Archives-Old/UML013/0025.html
var Page850 = charmap.CodePage858
