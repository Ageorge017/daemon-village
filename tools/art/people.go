package main

// person is the body the people share. Hats, hair, tools and clothes are laid
// over it, and give each their own outline. The digits are colours a figure
// chooses: 1-2 hair, 3-4 coat, 5 shirt, 6-7 trousers, 8 boots.
const person = `
........................
........................
.........111111.........
.......1111111111.......
......111111111112......
......111111111122......
......111sssssss12......
......11sssssssS12......
......1sssssssssS2......
......1sskwsskwsS2......
......1sskksskksS2......
......1smssssssmS2......
.......ssssrrsssS.......
........ssssssSS........
.......3335555334.......
.....33333355333344.....
....3333333553333344....
....3343333333333444....
....33.3333333334.44....
....ss.6666666667.SS....
.......6666..6677.......
.......6666..6677.......
......88888..88888......
........................`

var personWalk = [2]string{
	`
.......6666..6677.......
.......6666..88888......
......88888.............`,
	`
.......6666..6677.......
......88888..6677.......
.............88888......`,
}

// robeWalk shows one foot at a time below a long hem of colours 3 and 4.
var robeWalk = [2]string{
	"......333333333344......\n......88888.............",
	"......333333333344......\n.............88888......",
}

const (
	reelA = "..kkkkk..\n.kgggggk.\nkgkkgkkgk\nkgkkgkkgk\nkgggggggk\nkgkkgkkgk\nkgkkgkkgk\n.kgggggk.\n..kkkkk.."
	reelB = "..kkkkk..\n.kggkggk.\nkggkkkggk\nkgkgkgkgk\nkkkkgkkkk\nkgkgkgkgk\nkggkkkggk\n.kggkggk.\n..kkkkk.."

	shield = "kkkkkkkkk\nkuuuyUUUk\nkuuyyyUUk\nkuyyyyyUk\nkuuyyyUUk\n.kuuyUUk.\n..kuUUk..\n...kkk..."

	cloth1 = "kkkkkkkkkkkkkkkkkk\nkrwrwrwrwrwrwrwrwk\nkyyoyyoyyoyyoyyoyk\nkoyyoyyoyyoyyoyyok\nkrwrwrwrwrwrwrwrwk\nkkkkkkkkkkkkkkkkkk"
	cloth2 = "kkkkkkkkkkkkkkkkkk\nkwrwrwrwrwrwrwrwrk\nkyoyyoyyoyyoyyoyyk\nkyyoyyoyyoyyoyyoyk\nkwrwrwrwrwrwrwrwrk\nkkkkkkkkkkkkkkkkkk"
)

func init() {
	for name, f := range map[string]figure{
		"projectionist": {
			colors: "1z2Z3r4R5w6a7A8k",
			dress: []stamp{
				{6, 1, "__rrrrrrrR__\n__rrrrrrrR__\n__rrrrrrrR__\n__yyyyyyyY__"},
				{8, 11, "z......z\nzzzzzzzz"}, // moustache
				{10, 14, "kyyk"},
				{11, 16, "y\n.\ny"},
			},
			work: [4]stamp{{15, 12, reelA}, {15, 12, reelB}, {15, 12, reelA}, {15, 12, reelB}},
		},
		"butler": {
			colors: "1a2A3A4k5w6a7A8k",
			dress: []stamp{
				{6, 2, "..__aaaagg__\n._aaaaagggg_"},
				{10, 14, "kkkk"},
				{4, 19, "ww"},
				{5, 20, "AA..........AA\nAA..........AA"}, // coat tails
				{17, 11, "...y...\n.ggwGG.\nggwgGGG\nWWWWWWW\n..ww..."},
				{18, 18, "__\n__"},
			},
			// He lifts the cover off a steaming dinner.
			work: [4]stamp{
				{17, 10, "...y...\n.ggwGG.\nggwgGGG\nboooooB"},
				{17, 8, "...y...\n.ggwGG.\nggwgGGG\n_______\n_booo__\nboerooB"},
				{17, 7, "...y...\n.ggwGG.\nggwgGGG\n_______\n__w____\n_booo__\nboerooB"},
				{17, 8, "...y...\n.ggwGG.\nggwgGGG\n____w__\n_booo__\nboerooB"},
			},
		},
		"radio-operator": {
			colors: "1o2O3t4T5w6a7A8Z",
			dress: []stamp{
				{5, 1, "...gggggggg...\n.gg........gG.\ng............G\ng............G\ng............G\ng............G"},
				{3, 7, "aaa\naaA\naxA\naxA\naaA\nAAA"},
				{18, 7, "aaA\naAA\naxA\naxA\naAA\nAAA"},
				{5, 13, "GGGGkk"}, // microphone
			},
			work: [4]stamp{
				{18, 11, "....g\n....g\n.aaaA\n.axaA\n.aaaA\nssccA\nssaaA\n__aAA\n__"},
				{18, 10, "....y\n....g\n....g\n.aaaA\n.aeaA\nssaaA\nssccA\n__aaA\n__AAA"},
				{18, 11, "..y.g\n....g\n.aaaA\n.axaA\n.aaaA\nssccA\nssaaA\n__aAA\n__"},
				{18, 9, "...y.\n..y.y\n....g\n....g\n.aaaA\n.aeaA\nssaaA\nssccA\n__aaA\n__AAA"},
			},
		},
		"scout": {
			colors: "1z2Z3j4J5r6B7d8Z",
			dress: []stamp{
				{2, 1, "......nnnnnnnN......\n.....nnnnnnnnNN.....\n.....nnnnnnnnNN.....\n...._ZZZZZZZZZZ_....\nnnnnnnnnnnnnnnnnnnNN\n.NNNNNNNNNNNNNNNNNN."},
				{9, 16, "AA..AA\nAAAAAA\ncA..cA"}, // binoculars
			},
			work: [4]stamp{
				{13, 7, "........kkk\n..kkkkkkyck\nkkyyyyyyyck\n..kkkkkkyck\n....ss..kkk\n...jj......"},
				{13, 7, "........kkk\n..kkkkkkyck\nkkyyyyyyyck\n..kkkkkkyck\n....ss..kkk\n...jj......"},
				{13, 6, "........kkk\n...kkkkkyck\n..kyyyyyyck\nkkkkkkkkyck\n....ss..kkk\n....ss.....\n...jj......"},
				{13, 7, "........kkk\n..kkkkkkywk\nkkyyyyyyyck\n..kkkkkkyck\n....ss..kkk\n...jj......"},
			},
		},
		"librarian": {
			colors: "1f2F3p4P5w6P7P8Z",
			walk:   robeWalk,
			dress: []stamp{
				{9, 0, ".fffF.\nfffffF\n.dddd."},                 // a bun
				{8, 9, "y..yy..y\ny......y\n.yy..yy."}, // glasses
				{10, 14, "yyyy\n.yy."},
				{6, 19, "ppppppppppPP\nqqqqqqqqqqqq"},
				{16, 13, "kkkkkk\nkttttk\nktyytk\nkttttk\nkTTTTk\nkwwwwk\nkkkkkk"}, // a book
			},
			// The pages turn.
			work: [4]stamp{
				{5, 14, "kkkkkkkkkkkkk\nkwwwwwkwwwwWk\nkwaaawkwaaaWk\nkwwwwwkwwwwWk\nkwaaawkwaaaWk\nkTTTTTkTTTTTk\n.kkkkkkkkkkk."},
				{5, 14, "kkkkkkkkkkkkk\nkwwwwwkwwwwWk\nkwaaawkwaaaWk\nkwwwwwkwwwwWk\nkwaaawkwaaaWk\nkTTTTTkTTTTTk\n.kkkkkkkkkkk."},
				{5, 12, "......kww\n......kwwww\nkkkkkkkwwwwkk\nkwwwwwkwwwwWk\nkwaaawkwwwwWk\nkwwwwwkaaawWk\nkwaaawkwwwwWk\nkTTTTTkTTTTTk\n.kkkkkkkkkkk."},
				{5, 13, "...www\nkkwwwwkkkkkkk\nkwwwwwkwwwwWk\nkwwwwwkwaaaWk\nkwaawwkwwwwWk\nkwwwwwkwaaaWk\nkTTTTTkTTTTTk\n.kkkkkkkkkkk."},
			},
		},
		"gate-guard": {
			colors: "1g2G3r4R5y6a7A8A",
			dress: []stamp{
				{5, 6, "gGGGGGGGGGGGGG"},
				{11, 1, "rrrrr...\nrrrrrrr.\n..RRrrrr\n.....Rrr"},
				{1, 1, ".w.\nwwW\nwwW\n.W."},
				{2, 5, "n\nn\nn\nn\nn\nn\nn\nn\nn\nn\nn\nn\nn\nn\nn\nn\nn\nn"},
				{2, 16, "ss\nss"},
				{4, 18, "__\n__"},
				{15, 14, shield},
			},
			// The shield lights up as someone passes through.
			work: [4]stamp{
				{15, 13, "...ccc...\n.........\n....c....\n...ccc...\n....c...."},
				{15, 13, ".c.c.c.c.\n....c....\n...www...\n..cwwwc..\n...www...\n....c...."},
				{15, 12, "c.......c\n.........\n...ccc...\n..cwwwc..\n.cwwwwwc.\n..cwwwc..\n...ccc..."},
				{15, 13, ".c.c.c.c.\n....c....\n...www...\n..cwwwc..\n...www...\n....c...."},
			},
		},
		"painter": {
			colors: "1z2Z3w4W5w6u7U8z",
			dress: []stamp{
				{4, 0, "........U.......\n.....uuuuuu_....\n..uuuuuuuuuuuU..\n.uuuuuuuuuuuuUU.\n.uuuuuuuuuuUUUU.\n..UUUUUUUUUUUU.."},
				{9, 14, "rrrrrR\n..rr.."},
				{7, 19, "wwwwwwwwWW"},
				{8, 17, "y....u..\n...e...r"},
				{0, 15, ".nnnn.\nnrnynn\nnnnnen\nnunnnN\n.nnnN."}, // palette
			},
			work: [4]stamp{
				{17, 9, ".....rr\n....rr.\n...n...\n..n....\nss.....\nss.....\nww....."},
				{17, 11, "...rrrr\n..nn...\nss.....\nss.....\nww....."},
				{17, 9, ".....yy\n....yy.\n...n...\n..n....\nss.....\nss.....\nww....."},
				{17, 11, "...yyyy\n..nn...\nss.....\nss.....\nww....."},
			},
		},
		"doctor": {
			colors: "1z2Z3w4W5t6w7W8Z",
			walk:   robeWalk,
			dress: []stamp{
				{6, 5, "aaaaaaaaaaaa"},
				{9, 2, ".gGGg.\ngcwccG\nGccccG\n.GccG.\n..GG.."}, // head mirror
				{9, 14, "A....A\nA....A\n.A..A.\n..AA..\n..gG.."},
				{6, 19, "wwwwwWwwwwWW\nwwwwwWwwwwWW\nwwwwwWwwwwWW"},
			},
			// A clipboard fills up with notes.
			work: [4]stamp{
				{16, 12, "kkkkkkkk\nknnggnnk\nknwwwwnk\nknwwwwnk\nknwwwwnk\nknwwwwnk\nssnnnnnk\nkkkkkkkk"},
				{16, 12, "kkkkkkkk\nknnggnnk\nknaaawnk\nknwwwwnk\nknwwwwnk\nknwwwwnk\nssnnnnnk\nkkkkkkkk"},
				{16, 12, "kkkkkkkk\nknnggnnk\nknaaawnk\nknwwwwnk\nknaaaank\nknwwwwnk\nssnnnnnk\nkkkkkkkk"},
				{16, 12, "kkkkkkkk\nknnggnnk\nknaaawnk\nknwwwwnk\nknaaaank\nkneewwnk\nssnnnnnk\nkkkkkkkk"},
			},
		},
		"assistant": {
			colors: "1y2Y3t4T5w6t7T8w",
			walk: [2]string{
				".....tttwwwwwwwTTT......\n.......www..............",
				".....tttwwwwwwwTTT......\n..............www.......",
			},
			dress: []stamp{
				{5, 1, ".wwwwwwwwwwwW.\n_wwwwweewwwwW_\n__wwweeeewwW__\n__wwwweewwWW__"},
				{3, 7, ".ry\nyyy\nyyY\nyyY\nyY.\ny.."}, // bunches
				{18, 7, "yr.\nyyY\nyyY\nyYY\n.YY\n..Y"},
				{9, 16, "wwwwwW\nwweewW\nweeeeW\nwweewW\nwwwwwW"},
				{5, 20, ".ttwwwwwwwwTT.\ntttwwwwwwwwTTT"},
			},
			work: [4]stamp{
				{16, 12, ".kk.kk.\nkrrkrrk\nkrrrrrk\n.krrrk.\n..krk..\nss.k..."},
				{15, 11, ".kkk.kkk.\nkrrrkrrrk\nkrwrrrrrk\nkrrrrrrrk\n.krrrrrk.\n..krrrk..\n.sskrk...\n....k...."},
				{16, 12, ".kk.kk.\nkrrkrrk\nkrrrrrk\n.krrrk.\n..krk..\nss.k..."},
				{15, 11, ".kkk.kkk.\nkrrrkrrrk\nkrwrrrrrk\nkrrrrrrrk\n.krrrrrk.\n..krrrk..\n.sskrk...\n....k...."},
			},
		},
		"farmer": {
			colors: "1o2O3r4R5r6u7U8Z",
			dress: []stamp{
				{4, 1, "......yyyY......\n.....yyyyYY.....\n....yyyyyyYY....\n..__rrrrrrRR__..\n.yyyyyyyyyyyYYY.\nyyYyyyYyyyYyyYYY\nY.....y....Y...Y"},
				{8, 15, "u......U\nuuuuuuUU\nuuyuuyUU\nuuuuuuUU"},
				{20, 6, "g.g\ng.g\ngGg"},
				{21, 9, "n\nn\nn\nn\nn\nn\nn\nn\nn\nn\nn\nn\nn\nn"},
				{19, 16, "ssss"},
				{18, 18, "__\n__"},
			},
			work: [4]stamp{
				{18, 3, "..y.y.\n.yyyyY\nyyYyyY\n.yyYY."},
				{18, 2, "..yy..\n.yyyyY\nyyYyyY\n.yyYY.\n....y."},
				{18, 1, ".y.y..\n.yyyyY\nyyYyyY\n.yyYY.\n......\n.y...."},
				{18, 2, "..yy..\n.yyyyY\nyyYyyY\n.yyYY.\n......\n......\n....y."},
			},
		},
		"weaver": {
			colors: "sfSFmF1h2k3o4O5w6o7O8Z",
			lids:   'f',
			walk:   robeWalk,
			dress: []stamp{
				{8, 0, "..hhhh..\n.hhhhhh.\n.hhhhhh."},
				{6, 5, "tttttttttTTT"},
				{4, 8, "hh\nhh\nhk\nhh\nhh\nhk\nhh\nhh\ntt\nhh"}, // braids
				{18, 8, "hh\nhh\nhk\nhh\nhh\nhk\nhh\nhh\ntt\nhh"},
				{7, 17, "wrwrwrwrwR"},
				{6, 19, "ooooooooooOO\ntwtwtwtwtwtT\nooooooooooOO"},
			},
			work: [4]stamp{{3, 15, cloth1}, {3, 15, cloth2}, {3, 14, cloth1}, {3, 15, cloth2}},
		},
		"elder": {
			colors: "1w2W3e4E5e6e7E8Z",
			walk:   robeWalk,
			dress: []stamp{
				{6, 2, "...ssssss___\n_ssssssssSS_\nwssssssssSSW\nwsssssssssSW\nwwsssssssSWW"},
				{8, 8, "www.www"},
				{6, 11, "wwssssssssWW\n_wwwwrrwwWW_\n_wwwwwwwwWW_\n_wwwwwwwwWW_\n__wwwwwwWW__\n__wwwwwwWW__\n___wwwwWW___\n____wwWW____\n.....wW....."},
				{6, 20, "eeeeeeeeeeEE\neyyyyyyyyyyE"},
				{20, 11, ".nn.\nn..n\n...n\n...n\n...n\n...n\n...n\n...n\n...n\n...n\n...n\n...n"}, // cane
				{18, 17, "eesssn\n______"},
				{18, 18, "__\n__"},
			},
			work: [4]stamp{
				{5, 15, "kkkkkkkkkkkkk\nkwwwwwkwwwwWk\nkwaaawkwaaaWk\nkwwwwwkwwwwWk\nkwaaawkwaaaWk\nkBBBBBkBBBBBk\n.kkkkkkkkkkk."},
				{5, 15, "kkkkkkkkkkkkk\nkwwwwwkwwwwWk\nkwaaawkwaaaWk\nkwwwwwkwwwwWk\nkwaaawkwaaaWk\nkBBBBBkBBBBBk\n.kkkkkkkkkkk."},
				{5, 13, "......kww\n......kwwww\nkkkkkkkwwwwkk\nkwwwwwkwwwwWk\nkwaaawkwwwwWk\nkwwwwwkaaawWk\nkwaaawkwwwwWk\nkBBBBBkBBBBBk\n.kkkkkkkkkkk."},
				{5, 14, "...www\nkkwwwwkkkkkkk\nkwwwwwkwwwwWk\nkwwwwwkwaaaWk\nkwaawwkwwwwWk\nkwwwwwkwaaaWk\nkBBBBBkBBBBBk\n.kkkkkkkkkkk."},
			},
		},
	} {
		figures[name] = f
	}
}
