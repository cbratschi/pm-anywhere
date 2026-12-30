package main

import (
    "pmanywhere/internal/desktop"
    pm "pmanywhere/runtime"
)

// catalogueTags supplies the built-in catalog metadata. Local keys belong
// to the user and cannot establish the identity or features of a program.
var catalogueTags = map[string]struct {
    category, tags string
    recommended    bool
}{
    "files":    {"Files", "Drive tree · file management · bookmarks · XML", true},
    "fbthumb":  {"Graphics", "Thumbnails · photo browsing · experimental", false},
    "fbcenter": {"System", "Desktop controls · virtual volume · experimental", false},
    "editor":   {"Productivity", "Text editing · Save As · calculator · options", true},
    "mdiedit":  {"Productivity", "Multiple documents · experimental", false},
    "bitmap":   {"Graphics", "BMP · GPI · image arrays", false},
    "pmview":   {"Graphics", "Image editing · conversion · thumbnails · filters", true},
    "mixomat":  {"Multimedia", "Virtual Sound Blaster · mixer · audio", false},
    "doom":     {"Games", "DIVE · digital sound · MIDI · shareware", true},
    "sysbench": {"Diagnostics", "GPI · DIVE · benchmarking", false},
}

// applyCatalogueTags fills the page filter and preserves local search labels.
// Only the built-in catalog can recommend a program on the Discover page.
func applyCatalogueTags(choice *desktop.ApplicationChoice) {
    if entry, ok := catalogueTags[choice.Key]; ok {
        choice.Category, choice.Tags, choice.Recommended = entry.category, entry.tags, entry.recommended
    } else if choice.Category == "" {
        choice.Category = "Other"

        if choice.Demo {
            choice.Category = "Diagnostics"
        }
    }
}

// classicCatalogue is a curated discovery list. These entries are not
// downloadable or runnable from PM Anywhere until explicitly verified
// and acquisition/licensing requirements are resolved. A source link is
// informational, never an executable download action.
var classicCatalogue = []struct {
    key, name, category, tags, features, source string
}{
    {"newview", "NewView 2.19.9", "Documents", "INF · HLP · navigation · search", "Native OS/2 documentation reader; assess compatibility next.", "https://trac.netlabs.org/newview"},
    {"efte", "eFTE/2 1.01", "Development", "Text editor · syntax highlighting · folding", "PM and VIO programmer's editor; GPL or Artistic License.", "https://trac.netlabs.org/efte"},
    {"hexedit", "HexEdit/2", "Development", "Binary editor · search · GPLv2", "Native hexadecimal editing utility.", "https://github.com/OS2World/APP-EDITOR-HexEdit2"},
    {"fm2", "File Manager/2", "Files", "Archives · file comparisons · GPL", "Advanced graphical file management.", "https://trac.netlabs.org/fm2"},
    {"archiveviewer", "Archive Viewer 2.25", "Files", "Archive inspection · extraction · GPL", "Browse and extract archives; VX-REXX dependency.", "https://altsan.org/programming/os2/index.html#arcview"},
    {"lucide", "Lucide 1.5.0", "Documents", "PDF · DjVu · JPEG · SOM plugins", "Native document viewer; runtime packages and compatibility need assessment.", "https://trac.netlabs.org/lucide/"},
    {"pm123", "PM123 1.42 beta", "Multimedia", "Gapless playback · playlists · DART · plugins", "Native audio player, with AAC/FLAC support and nested playlists.", "https://www.maazl.de/project/pm123/"},
    {"pmmail", "PMMail/2", "Communications", "Email · filtering · licensed software", "Native email client; exact licensing and network compatibility must be checked.", "https://www.ecsoft2.org/pmmail"},
    {"works", "IBM Works", "Productivity", "Office suite · original media", "Integrated productivity applications from the Warp BonusPak; requires legally obtained original media.", "https://www.arcanoae.com/wiki/arcaos/post-install-tips-hints/installing-ibm-works-on-arcaos/"},
    {"lotus", "Lotus SmartSuite", "Productivity", "Word processing · spreadsheets · presentations · database", "Full OS/2 Warp 4 office suite; commercial original media.", "https://diswww.mit.edu/bloom-picayune/os2ann/4516"},
    {"describe", "DeScribe 5", "Productivity", "Word processing · publishing", "Advanced native office word processor.", "https://ecsoft2.org/describe-os2"},
    {"maul", "Maul Publisher", "Graphics", "Desktop publishing · layout · printing", "Native rich document layout and publishing.", "https://ecomstation.com/product_info.phtml?title=Software&url=nls%2Fen%2Fcontent%2Ftour-software.html"},
    {"embellish", "Embellish", "Graphics", "Image editor · objects · effects", "Dadaware image editing and graphic design application.", "https://diswww.mit.edu/bloom-picayune/os2ann/3164"},
    {"visualage", "VisualAge C++ 3.0", "Development", "C/C++ · debugger · visual development", "Original IBM commercial OS/2 development environment.", "https://public.dhe.ibm.com/s390/c370/oldnews/1995/JULY.HTML"},
    {"galciv", "Galactic Civilizations II", "Games", "Space strategy · commercial", "Landmark Stardock OS/2 strategy game; 2.5 edition published in 1996.", "https://archive.stardock.com/products/soft_fun/galciv2.html"},
    {"trials", "Trials of Battle", "Games", "3D · DIVE · DART", "Native OS/2 3D game; publisher no longer sells it.", "https://archive.stardock.com/products/tob/"},
    {"xworkplace", "XWorkplace", "System", "Workplace Shell extensions · GPLv2", "Major open-source WPS enhancement; requires broader OS/2 shell support.", "https://trac.netlabs.org/xworkplace"},
    {"colorworks", "ColorWorks V2", "Graphics", "Raster editing · filters", "Original OS/2 graphics editor; compatibility and rights need assessment.", "https://www.ecsoft2.org/colorworks"},
    {"simcity", "SimCity 2000", "Games", "City simulation · commercial", "Original native OS/2 version announced in 1995.", "https://groups.google.com/g/comp.os.os2.beta/c/s5DMBeOU0Dw"},
}

// discoveryChoices supplies informative classics, deliberately separate
// from locally runnable programs and from test binaries.
func discoveryChoices() []desktop.ApplicationChoice {
    var result []desktop.ApplicationChoice
    var source *pm.Image

    for _, entry := range classicCatalogue {
        result = append(result, desktop.ApplicationChoice{
            Key:      "classic-" + entry.key,
            Name:     entry.name,
            Category: entry.category,
            Tags:     entry.tags,
            Detail:   entry.features,
            Features: entry.features,
            Status:   "Not yet verified in PM Anywhere · source information only",
            Updated:  "Unknown",
            Size:     "Unknown",
            Showcase: true,
            Source:   entry.source,
            Icon:     source.ApplicationIcon(),
        })
    }

    return result
}
