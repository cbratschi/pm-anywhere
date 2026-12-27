package pm

import (
    "image"
    "image/color"
)

// systemSymbol expands a square PM pixel mask. Each character is one
// logical pel. A period is transparent. The other entries are opaque RGB
// swatches, including the outline, shadow and raised highlights.
func systemSymbol(mask []string) *image.RGBA {
    const opaque = 0xff

    palette := map[byte]color.RGBA{
        'k': {0x0d, 0x0e, 0x25, opaque},
        's': {0x78, 0x78, 0x80, opaque},
        'w': {0xff, 0xff, 0xff, opaque},
        'c': {0xbb, 0xce, 0xea, opaque},
        'n': {0x08, 0x0c, 0x65, opaque},
        'b': {0x18, 0x20, 0xaa, opaque},
        'a': {0x32, 0xc9, 0xe0, opaque},
        'y': {0xff, 0xd4, 0x16, opaque},
        'p': {0xff, 0xff, 0x97, opaque},
        'g': {0xcf, 0x88, 0x06, opaque},
        'r': {0xdb, 0x19, 0x20, opaque},
        'o': {0xff, 0x85, 0x72, opaque},
        'm': {0x90, 0x00, 0x12, opaque},
    }
    result := image.NewRGBA(image.Rect(0, 0, len(mask), len(mask)))

    for y, row := range mask {
        for x := range len(row) {
            result.SetRGBA(x, y, palette[row[x]])
        }
    }

    return result
}

// messageIcon maps PM message-box styles to fixed masks free of host fonts.
// Unspecified or unsupported icon bits leave the text at the left margin.
func messageIcon(kind int) *image.RGBA {
    switch kind {
        case mbIconQuestion:
            return systemSymbol(querySymbol[:])

        case mbIconExclamation:
            return systemSymbol(warningSymbol[:])

        case mbIconAsterisk:
            return systemSymbol(infoSymbol[:])

        case mbIconHand:
            return systemSymbol(stopSymbol[:])
    }

    return nil
}

// frameSymbol is the 16-pel PM Anywhere miniature for resource-free dialogs.
var frameSymbol = [...]string{
    "kkkkkkkkkkkkkkkk",
    "kwwwbbbbbbbbwwsk",
    "kwkwbbbbbbbbksck",
    "kcccccccccccccck",
    "kbnnnnnnnnnnnnbk",
    "kbwwwwnbwbbwbnbk",
    "kbwbbwnbwwwwbnbk",
    "kbwwwwnbwbwwbnbk",
    "kbwbbbbbwbbwbnsk",
    "kbwbbbbbwbbwbnsk",
    "kbnnnnnnnnnnnnbk",
    "kbnnnnnnnnnnnnbk",
    "krrrrryyyyyaaaak",
    "kmmmmgggggaaaaak",
    "kssssssssssssssk",
    "kkkkkkkkkkkkkkkk",
}

// querySymbol is the PM question balloon at its original logical size.
var querySymbol = [messageIconSize]string{
    "................................",
    "..........kkkkkkkkkkk...........",
    ".......kkkwwwwwwwwwwwkkk........",
    ".....kkwwwwwwwwwwwwwwwwwkk......",
    "....kwwwwwwwwwwwwwwwwwwwwwk.....",
    "...kwwwwwwwwwwwwwwwwwwwwwwwk....",
    "...kwwwwwwwwwbbbbbbwwwwwwwwks...",
    "..kwwwwwwwwbbbbbbbbbbwwwwwwcks..",
    "..kwwwwwwwbbbccccccbbbwwwwwwks..",
    "..kwwwwwwwbbbcwwwwwbbbcwwwwwkss.",
    ".kwwwwwwwwbbbcwwwwwbbbcwwwwwcks.",
    ".kwwwwwwwwwcccwwwwbbbbcwwwwwcks.",
    ".kwwwwwwwwwwwwwwwbbbbccwwwwwckss",
    ".kwwwwwwwwwwwwwbbbbbccwwwwwwckss",
    ".kwwwwwwwwwwwwbbbbcccwwwwwwwckss",
    ".kwwwwwwwwwwwwbbbccwwwwwwwwwckss",
    ".kwwwwwwwwwwwwbbbcwwwwwwwwwcckss",
    ".kwwwwwwwwwwwwwcccwwwwwwwwwcckss",
    "..kwwwwwwwwwwwwwwwwwwwwwwwwcksss",
    "..kwwwwwwwwwwwbbbwwwwwwwwwccksss",
    "..kwwwwwwwwwwwbbbcwwwwwwwwcckss.",
    "...kwwwwwwwwwwbbbcwwwwwwwccksss.",
    "...kwwwwwwwwwwwcccwwwwwwcccksss.",
    "....kwwwwwwwwwwwwwwwwwccccksss..",
    ".....kkwwwwwwwwwwwwccccckkssss..",
    "......skwwccccccccccckkksssss...",
    ".......skccckkkkkkkkksssssss....",
    ".......kwcckssssssssssssss......",
    ".......kwkkssssssssssss.........",
    ".......kksssss..................",
    ".........ssss...................",
    ".........ss.....................",
}

// warningSymbol is the PM caution triangle at its original logical size.
var warningSymbol = [messageIconSize]string{
    "................................",
    "..............kkk...............",
    "..............kpk...............",
    ".............kppyks.............",
    ".............kppyks.............",
    "............kppyyyks............",
    "............kppyyyks............",
    "...........kppyyyyyks...........",
    "...........kppyyyyyks...........",
    "..........kppyyyyyyyks..........",
    "..........kppyyyyyyyks..........",
    ".........kppyykkkyyyyks.........",
    ".........kppykkkkkyyyks.........",
    "........kppyykkkkkgyyyks........",
    "........kppyykkkkkgyyyks........",
    ".......kppyyyykkkggyyyyks.......",
    ".......kppyyyykkkgyyyyyks.......",
    "......kppyyyyykkkgyyyyyyks......",
    "......kppyyyyykkkgyyyyyyks......",
    ".....kppyyyyyyykggyyyyyyyks.....",
    ".....kppyyyyyyyygyyyyyyyyks.....",
    "....kppyyyyyyyyyyyyyyyyyyyks....",
    "....kppyyyyyyykkkyyyyyyyyyks....",
    "...kppyyyyyyyykkkgyyyyyyyyyks...",
    "...kppyyyyyyyykkkgyyyyyyyyyks...",
    "..kppyyyyyyyyyygggyyyyyyyyyyks..",
    "..kppyyyyyyyyyyyyyyyyyyyyyyyks..",
    ".kppgggggggggggggggggggggggggks.",
    ".kkkkkkkkkkkkkkkkkkkkkkkkkkkkks.",
    "...sssssssssssssssssssssssssssss",
    "...sssssssssssssssssssssssssssss",
    "................................",
}

// infoSymbol is the PM information badge at its original logical size.
var infoSymbol = [messageIconSize]string{
    "................................",
    ".............kkkkk..............",
    "..........kkkaaaaakkk...........",
    "........kkaaaaabbbbbakk.........",
    "......kkaaaabbbbbbbbbbbkk.......",
    ".....kaaaabbbbbbbbbbbbbbbk......",
    "....kaaabbbbbbwwwbbbbbbbbbk.....",
    "....kaabbbbbbwwwwwbbbbbbbbks....",
    "...kaabbbbbbbwwwwwnbbbbbbbbks...",
    "...kaabbbbbbbbwwwnnbbbbbbbbks...",
    "..kaabbbbbbbbbbnnnbbbbbbbbbnks..",
    "..kaabbbbbbbbbbbbbbbbbbbbbbbks..",
    "..kabbbbbbbwwwwwwbbbbbbbbbbbkss.",
    ".kaabbbbbbbwwwwwwnbbbbbbbbbbnks.",
    ".kaabbbbbbbbnwwwwnbbbbbbbbbbnks.",
    ".kabbbbbbbbbbwwwwnbbbbbbbbbbnkss",
    ".kabbbbbbbbbbwwwwnbbbbbbbbbnnkss",
    ".kabbbbbbbbbbwwwwnbbbbbbbbbnnkss",
    "..kbbbbbbbbbbwwwwnbbbbbbbbbnksss",
    "..kbbbbbbbbbbwwwwnbbbbbbbbnnksss",
    "..kabbbbbbbbbwwwwnbbbbbbbbnnkss.",
    "...kbbbbbbbwwwwwwwwbbbbbbnnksss.",
    "...kbbbbbbbwwwwwwwwnbbbbbnnksss.",
    "....kbbbbbbbnnnnnnnnbbbbnnksss..",
    "....kbbbbbbbbbbbbbbbbbbnnnksss..",
    ".....kbbbbbbbbbbbbbbbnnnnksss...",
    "......kkbbbbbbbbbbbnnnnkkssss...",
    ".......skknbbbbbnnnnnkksssss....",
    "........sskkknnnnnkkkssssss.....",
    "..........ssskkkkksssssss.......",
    "............sssssssssss.........",
    "...............sssss............",
}

// stopSymbol is the PM critical stop octagon at its original logical size.
var stopSymbol = [messageIconSize]string{
    "................................",
    ".........kkkkkkkkkkkkk..........",
    "........koooooooooooook.........",
    ".......kooorrrrrrrrrrrrk........",
    "......kooorrrrrrrrrrrrrrk.......",
    ".....kooorrrrrrrrrrrrrrrrk......",
    "....kooorrrrrrrrrrrrrrrrrrk.....",
    "...kooorrrrrrrrrrrrrrrrrrrrk....",
    "..kooorrrwwrrrrrrrrrwwrrrrrrk...",
    ".kooorrrwwwwrrrrrrrwwwwrrrrrmk..",
    ".koorrrrwwwwwrrrrrwwwwwmrrrrmks.",
    ".korrrrrrwwwwwrrrwwwwwmmrrrrmkss",
    ".korrrrrrrwwwwwrwwwwwmmrrrrrmkss",
    ".korrrrrrrrwwwwwwwwwmmrrrrrrmkss",
    ".korrrrrrrrrwwwwwwwmmrrrrrrrmkss",
    ".korrrrrrrrrrwwwwwmmrrrrrrrrmkss",
    ".korrrrrrrrrwwwwwwwrrrrrrrrrmkss",
    ".korrrrrrrrwwwwwwwwwrrrrrrrrmkss",
    ".korrrrrrrwwwwwmwwwwwrrrrrrrmkss",
    ".korrrrrrwwwwwmmrwwwwwrrrrrrmkss",
    ".korrrrrwwwwwmmrrrwwwwwrrrrmmkss",
    ".korrrrrwwwwmmrrrrrwwwwmrrmmmkss",
    "..krrrrrrwwmmrrrrrrrwwmmrmmmksss",
    "...krrrrrrmmrrrrrrrrrmmrmmmkssss",
    "....krrrrrrrrrrrrrrrrrrmmmkssss.",
    ".....krrrrrrrrrrrrrrrrmmmkssss..",
    "......krrrrrrrrrrrrrrmmmkssss...",
    ".......krrrrrrrrrrrrmmmkssss....",
    "........kmmmmmmmmmmmmmkssss.....",
    ".........kkkkkkkkkkkkkssss......",
    "..........sssssssssssssss.......",
    "...........sssssssssssss........",
}
