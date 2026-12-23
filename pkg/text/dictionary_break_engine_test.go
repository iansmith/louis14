package text

import (
	"regexp"
	"strings"
	"testing"
)

// The sentences marked rbbitst.txt are from ICU's test data,
// source/test/testdata/rbbitst.txt of chromium/deps/icu @
// d578f2e8b7bd5938e21cfb6bf15c079e0aa5b738, under the licence in
// brkitr/LICENSE. A bullet is a line break opportunity, as in that file.

// withLineBreaks returns text with a bullet at each of the positions, byte
// offsets, that is inside it.
func withLineBreaks(text string, positions []int) string {
	var b strings.Builder
	start := 0
	for _, position := range positions {
		if position < len(text) {
			b.WriteString(text[start:position] + "•")
			start = position
		}
	}
	return b.String() + text[start:]
}

// checkIteratorLineBreaks checks that the iterator over want without its
// bullets has its line break opportunities at them.
func checkIteratorLineBreaks(t *testing.T, it *LazyLineBreakIterator, text, want string) {
	t.Helper()
	if got := withLineBreaks(text, isBreakablePositions(it, text)); got != want {
		t.Errorf("locale %q, type %d: IsBreakable at\n     %s\nwant %s", it.Locale(), it.BreakType(), got, want)
	}
	if got := withLineBreaks(text, nextBreakOpportunities(it, text)); got != want {
		t.Errorf("locale %q, type %d: NextBreakOpportunity gives\n     %s\nwant %s", it.Locale(), it.BreakType(), got, want)
	}
}

// checkLineBreaks is checkIteratorLineBreaks of a new iterator.
func checkLineBreaks(t *testing.T, want, locale string, breakType LineBreakType) {
	t.Helper()
	text := strings.ReplaceAll(want, "•", "")
	checkIteratorLineBreaks(t, NewLazyLineBreakIterator(text, locale, breakType), text, want)
}

// Text in Thai, Lao, Burmese and Khmer, which have no spaces between words,
// breaks between the words of ICU's dictionaries
// (RuleBasedBreakIterator::DictionaryCache::populateDictionary,
// source/common/rbbi_cache.cpp:120-201, and the engines of
// source/common/dictbe.cpp, @ d578f2e8). ICU chooses the engine by the
// characters, so neither the language of the content nor the rules
// line-break chooses make a difference.
//
// The sentences are from the <line> and the <word> tests of rbbitst.txt:
// between two letters both kinds of break are the same.
func TestDictionaryLineBreaks(t *testing.T) {
	for _, tc := range []struct {
		name      string
		sentences []string
	}{
		{"Thai, rbbitst.txt:1331-1427 and :1507-1512", []string{
			`0E01ู •กิน•กุ้ง •ปิ้่•งอ•ยู่•ใน•ถ้ำ`,
			`สถานีฯ•จะ•ระดม•เจ้า•หน้าที่•ออก•มา•เร่ง•ระบาย•อย่าง•เต็ม•ฯลฯ•ที่•นั้น`,
			`ปี•พุทธศักราช •2545 •เป็น•ปี•ฉลอง•ครบ•รอบ •"๒๒๐ •ปี" •ของ•กรุง•รัตนโกสินทร์ •(กรุงเทพฯ•หรือ •Bangkok)`,
			`ไปๆ•มาๆ•ระหว่าง•กรุง•เทพ•และ•เฃี•ยง•ใหม่`,
			`ใช•มั้ย`,
			`มั๊ยล่ะ•ที่รัก`,
			`เล่น•ผ่าน•ทาง•บลูทูธ•บน•อุปกรณ์`,
			`ไป•ที่•ซานฟรานซิสโก`,
			`แท็ก•แอปพลิเคชัน•เป็น•พิเศษ`,
			`เบ•เบราว์เซอร์•โพ•โพสต์•โพสท์`,
			`อัปเดต•อีเวนต์`,
			`แอป์•นี้•ไม่•รองรับ •Android •เวอร์ชัน•ล่าสุด •หาก•แอป•นี้•เข้า•ถึง•ไฟล์•เพลง•และ•ไฟล์•เสียง•ได้ •ก็•จะ•ได้•รับ•อนุญาต•ให้•เข้า•ถึง•รูปภาพ•และ•วิดีโอ•ด้วย`,
			`บท•ที่๑พายุ•ไซโคลน•โด•โรธี•อาศัย•อยู่•ท่ามกลาง•ทุ่งใหญ่•ใน•แคนซัส•กับ•ลุง•เฮ•นรี•ชาวไร่•และ•ป้า•เอ็ม•ภรรยา•ชาวไร่•บ้าน•ของ•พวก•เขา•หลัง•เล็ก•เพราะ•ไม้•สร้าง•บ้าน•ต้อง•ขน•มา•ด้วย•เกวียน•เป็น•ระยะ•ทาง•หลาย•ไมล์`,
		}},
		// rbbitst.txt has a break after the solidus of north/south, which
		// ICU gives; Blink does not ask ICU between two characters of its
		// Latin table (LazyLineBreakIterator::ShouldBreakFast).
		{"Thai in English, rbbitst.txt:1261-1269", []string{
			`Northern •Thailand •is •a •mountainous •area. •Parallel •mountain •ranges •extend •from •the •Daen •Lao •Range •(ทิว•เขา•แดน•ลาว), •in •the •southern •region •of •the •Shan •Hills, •in •a •north/south •direction, •the •Dawna •Range •(ทิว•เขา•ดอย•มอน•กุ•จู) •forming •the •western •border •of •Thailand •between •Mae •Hong •Son •and •the •Salween •River, •the •Thanon •Thong •Chai •Range •(เทือก•เขา•ถนน•ธงชัย), •the •Khun •Tan •Range •(ดอย•ขุน•ตาน), •the •Phi •Pan •Nam •Range •(ทิว•เขา•ผี•ปัน•น้ำ), •as •well •as •the •western •part •of •the •Luang •Prabang •Range •(ทิว•เขา•หลวง•พระ•บาง).`,
		}},
		{"Lao, rbbitst.txt:1434-1444", []string{
			`ສະບາຍດີ`,
			`ດີ•ຂອບໃຈ`,
			`ເຈົ້າ•ເວົ້າ•ພາສາ•ອັງກິດ•ໄດ້•ບໍ່`,
			`ກະລຸນາ•ເວົ້າ•ຊ້າ•ໆ`,
			`ກໍ•ກໍ່•ກໍ້`,
			`ໄຮ•ໄຮ່•ໄຮ້`,
		}},
		// The text of "Chromium's dictionary" is from rbbitst.txt:1442-1447
		// and :1474-1497, but breaks elsewhere than there: Chromium ships
		// shorter Lao and Khmer dictionaries than ICU
		// (README.chromium:142-147 @ d578f2e8), and higher Khmer thresholds
		// (patches/khmer-dictbe.patch). ICU's algorithm gives these breaks
		// with Chromium's data, and rbbitst.txt's with ICU's.
		{"Lao, Chromium's dictionary", []string{
			`ກ•ວາກຊ•ວາກ•ກະ•ເຈາະ•ກະ•ຈອກ`,
			`ກະຊວງ•ປ້ອງກັນ•ຄວາມ•ສະຫງົບ`,
			`ຣະ•ຄັງ•ຣະມາ•ລູ•ຊີ•ເຟີ`,
		}},
		{"Burmese, rbbitst.txt:1456-1460", []string{
			`လူ•တိုင်း•သည် •တူညီ •လွတ်လပ်•သော •ဂုဏ်•သိ•က္•ခါ•ဖြ•င့် •လည်းကောင်း၊ `,
			`တူညီ•လွတ်လပ်•သော •အ•ခွ•င့်•အရေး•များ•ဖြ•င့် •လည်းကောင်း၊ •မွေး•ဖွား•လာ•သူများ •ဖြစ်သည်။`,
			`ထို•သူ•တို့၌ •ပိုင်းခြား •ဝေဖန်•တတ်•သော •ဉာဏ်•နှ•င့် •ကျ•င့်•ဝတ် •သိတတ်•သော •စိတ်•တို့•ရှိ•ကြ၍ `,
			`ထို•သူ•တို့သည် •အချင်းချင်း •မေတ္တာ•ထား၍ •ဆက်ဆံ•ကျ•င့်•သုံး`,
		}},
		{"Khmer, rbbitst.txt:1486-1496", []string{
			`មិន•អាច•ឲ្យ•យើង•ធ្វើ•កសិកម្ម•បាន•ឡើយ`,
			`បន្ត•សេចក្ត•ទៅទៀត`,
			`ក្រុម•ប៉ូលិស•បណ្តាក់•គ្នា`,
			`ជា•មេចោរ•ខ្ញុំ•នឹង•ស្លាប់•ទៅវិញ•ជា•មេចោរ`,
			`ឯ•ការ•វាយ•ផ្ចាល•ដែល•នាំ`,
			`យក•ទៅ•សម្លាប់ចោល•ស្ងាត់`,
			`ត្រូវ•បាន•គេ•សម្លាប់`,
		}},
		{"Khmer, Chromium's dictionary", []string{
			`តើ•លោក•មកពី•ប្រទេសណា`,
			`សណ្ដូកកបណ្ដែត•ខ្លួន`,
			`ពណ៌ស•ម្ដេចថា•ខ្មៅ`,
			`ប្រយោគ•ពីរបៀប•ដែល•និង•ភាព•ផ្សេង•គ្នា•ដែល•អាច•ចូល`,
			`សូម•ចំណាយ•ពេល•បន្តិច•ដើម្បី•អធិស្ឋានអរ•ព្រះគុណ•ដល់•ព្រះអង្គ`,
			`ការថោក•ទាប•បរិប្បូណ៌•ដោយ`,
			`ប្រើ•ប្រាស់•ស្អាត•ទាំង•ចិត្ត•សិស្ស•នោះ`,
			`បើ•អ្នក•ប្រព្រឺត្ត•អំពើ•អាក្រក់•មុខជា•មាន`,
			`ប្រដាប់•ប្រដារ•រៀន•សូត្រ•បន្ទប់•រៀន`,
			`ដើរតួ•មនុស្សគ•ឥត•បញ្ចេញ•យោបល់សោះ•ឡើយ`,
			`គ្មាន•សុខ•សំរាន្តដងណា`,
			`បាន•សុខ•ភាព•បរិប្បូណ៌`,
			`គេដឹក•ទៅ•សំឡាប់`,
			`នៅ•ក្នុង•ស្រុកខ្លងហ្ស៊ុន`,
		}},
		{"WPT css-text/word-break", []string{
			"ภาษา•ไทย•ภาษา•ไทย",
			"ພາສາ•ລາວ•ພາສາ•ລາວ•ພາສາ•ລາວ",
			"ភាសាខ្មែរ•ភាសាខ្មែរ•ភាសាខ្មែរ",
			"မြန်မာ•စာ•မြန်မာ•စာ•မြန်မာ•စာ",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, want := range tc.sentences {
				for _, rules := range []struct {
					locale     string
					strictness LineBreakStrictness
				}{
					{"", LineBreakStrictnessDefault},
					{"th", LineBreakStrictnessDefault},
					{"zh", LineBreakStrictnessDefault},
					{"ja", LineBreakStrictnessStrict},
					{"ja", LineBreakStrictnessLoose},
				} {
					text := strings.ReplaceAll(want, "•", "")
					it := NewLazyLineBreakIterator(text, rules.locale, LineBreakNormal)
					it.SetStrictness(rules.strictness)
					checkIteratorLineBreaks(t, it, text, want)
				}
			}
		})
	}
}

// The dictionaries divide only the runs of their scripts: what is between
// them, and between them and other text, keeps the breaks of UAX #14, where
// class SA is AL (LB1).
func TestDictionaryLineBreaksInMixedText(t *testing.T) {
	for _, want := range []string{
		"ภาษา•ไทยabcภาษา•ไทย",      // Latin letters: no break (LB28)
		"ภาษา•ไทย123ภาษา•ไทย",      // digits: no break (LB23)
		"ภาษา•ไทย •ภาษา•ไทย",       // a space
		"(ภาษา•ไทย), •“ภาษา•ไทย”.", // punctuation (LB13, LB14, LB19)
		"ภาษา•ไทย•標•準•ภาษา•ไทย",    // ideographs (LB31)
		"ภาษา•ไทยພາສາ•ລາວ",         // two engines, one after the other
		"ภาษา•ไทย\u2060ภาษา•ไทย",   // U+2060 WORD JOINER (LB11)
		"ภาษา•ไทย\u200B•ภาษา•ไทย",  // U+200B ZERO WIDTH SPACE (LB8)
		"ภาษา•ไทย-•ภาษา•ไทย",       // a hyphen (LB21)
	} {
		checkLineBreaks(t, want, "th", LineBreakNormal)
	}
}

// A run too short for two words is not divided: ThaiBreakEngine wants five
// characters (dictbe.cpp:241-244 @ d578f2e8), the others four (:480, :673,
// :879).
func TestDictionaryLineBreaksShortRun(t *testing.T) {
	for _, want := range []string{
		"มามา",             // มา twice, a word each
		"มา•มา•มา",         // and three times
		"ມາມ",              // three characters of Lao
		"ມາ•ມາ",            // and four
		"ค", "မ", "ក", "ມ", // a character alone
	} {
		checkLineBreaks(t, want, "", LineBreakNormal)
	}
}

// The dictionaries see only the text from the iterator's start offset, as
// ICU sees only what Blink hands it (text_break_iterator.h:237-240 @
// a9f50e52): มา three times is divided, but the two left after the first are
// a run too short to divide. Blink's LineBreaker sets the offset to the start
// of each line (line_breaker.cc:550 @ a9f50e52); louis14's does not yet.
func TestDictionaryLineBreaksFromStartOffset(t *testing.T) {
	const text = "มามามา"
	it := NewLazyLineBreakIterator(text, "th", LineBreakNormal)
	// From the start of the text; SetStartOffset must drop these breaks.
	checkIteratorLineBreaks(t, it, text, "มา•มา•มา")
	at := len("มา")
	it.SetStartOffset(at)
	if got := it.NextBreakOpportunity(at); got != len(text) {
		t.Errorf("NextBreakOpportunity after the start offset = %d, want the end of the text, %d", got, len(text))
	}
}

// No line breaks before a combining mark, whatever the dictionary says, in
// text that is no word of it either (fMarkSet, dictbe.cpp:360-365 @
// d578f2e8), nor between a run of a script and a mark of another. break-all
// is another matter: see TestDictionaryLineBreaksByBreakType. So is a mark
// after a Thai suffix: see TestDictionaryLineBreaksBeforeMarkAfterThaiSuffix.
func TestDictionaryLineBreaksNotBeforeMark(t *testing.T) {
	breakBeforeMark := regexp.MustCompile(`•\p{M}`)
	for _, text := range []string{
		strings.Repeat("กุ้ง์ที่น้ำ่", 6),
		strings.Repeat("ກຸ້ງທີ່ນ້ຳ່", 6),
		strings.Repeat("ខ្មែរ្ក្ម៉ាំ", 6),
		strings.Repeat("မြန်မာ္စ့်ို", 6),
		"ภาษาไทย\u0301ภาษาไทย",
	} {
		for _, breakType := range []LineBreakType{LineBreakNormal, LineBreakKeepAll} {
			got := withLineBreaks(text, isBreakablePositions(NewLazyLineBreakIterator(text, "", breakType), text))
			if !strings.Contains(got, "•") {
				t.Errorf("type %d: no break in %s, so nothing is tested", breakType, got)
			}
			if breakBeforeMark.MatchString(got) {
				t.Errorf("type %d: a break before a mark: %s", breakType, got)
			}
		}
	}
}

// ICU skips the marks after a word, then looks for PAIYANNOI and MAIYAMOK
// (dictbe.cpp:360-365, then :371-405, @ d578f2e8), so a mark of the script
// after such a suffix has a break before it. No word is written so.
func TestDictionaryLineBreaksBeforeMarkAfterThaiSuffix(t *testing.T) {
	checkLineBreaks(t, "ภาษาฯๆ•\u0E48•ภาษา•ไทย", "th", LineBreakNormal)
}

// word-break: keep-all has the dictionaries' breaks: ShouldKeepAfterKeepAll
// keeps nothing of class SA together (text_break_iterator.cc:157-165 @
// a9f50e52). break-all breaks between any two characters of class SA
// (ShouldBreakAfterBreakAll and its table, :78 for SA, @ a9f50e52), and the
// marks of these scripts are of that class too: a line is kept from breaking
// inside a cluster by the shape result, not by the iterator.
func TestDictionaryLineBreaksByBreakType(t *testing.T) {
	checkLineBreaks(t, "ภาษา•ไทย•ภาษา•ไทย •標準", "th", LineBreakKeepAll)
	checkLineBreaks(t, "ภ•า•ษ•า•ไ•ท•ย•ภ•า•ษ•า•ไ•ท•ย •標•準", "th", LineBreakBreakAll)
	checkLineBreaks(t, "မ•ြ•န•်•မ•ာ•စ•ာ", "my", LineBreakBreakAll)
}

// Text the engines have nothing to do with keeps the breaks of UAX #14: ICU
// has no dictionary for Tai Le, New Tai Lue and Tai Tham, which are of class
// SA as well (data/brkitr/root.txt @ d578f2e8), and the engine it has for
// them finds no break (UnhandledEngine::findBreaks, brkeng.cpp:79-94). Tibetan
// and Devanagari are not of the class.
func TestDictionaryLineBreaksOfOtherScripts(t *testing.T) {
	for _, want := range []string{
		"ᥖᥭᥰᥖᥬᥳᥑᥨᥒᥰᥖᥭᥰᥖᥬᥳᥑᥨᥒᥰ",
		"ᦅᧄᦺᦑᦟᦹᧉᦅᧄᦺᦑᦟᦹᧉ",
		"ལྷ་•སའི་•སྐད་•ལྷ་•སའི་•སྐད་",
		"हिंदी •हिंदी",
		"plain •Latin •text",
		"標•準•萬•國•碼",
	} {
		checkLineBreaks(t, want, "", LineBreakNormal)
	}
}
