package notify

import (
	"strings"
	"unicode/utf8"
)

const ellipsis = "…"

// TruncateBytes truncates s to at most max bytes, guaranteeing valid UTF-8 without splitting characters.
//
// Why it must cut on character boundaries: WeCom group bot markdown has a hard 4096-**byte** limit (not
// characters), and one CJK character is 3 bytes. Slicing directly by bytes would cut a character in half and produce invalid
// UTF-8, which the platform either rejects outright or displays as garbled boxes. The approach here is to step back from the budget position
// to the nearest rune start byte (utf8.RuneStart detects continuation bytes 0b10xxxxxx).
//
// max<=0 means no limit. An ellipsis is appended after truncation, unless max is too small to fit it.
func TruncateBytes(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	budget := max - len(ellipsis)
	suffix := ellipsis
	if budget < 0 {
		// max is shorter than the ellipsis: drop the ellipsis and truncate plainly, so the result never exceeds max.
		budget = max
		suffix = ""
	}
	cut := budget
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + suffix
}

// OneLine collapses multi-line text into a single line: folds all whitespace, then truncates by character count.
// Used for IM message title lines: summaries often contain newlines, which break the layout when put straight into tables/titles.
// max<=0 means no length limit.
func OneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	return TruncateRunes(s, max)
}

// TruncateRunes truncates s to at most max characters (not bytes), appending an ellipsis when it overflows.
// max<=0 means no limit.
//
// The difference from TruncateBytes is the platform's unit: WeCom limits by bytes, Telegram by characters.
// Using the wrong unit raises no error; it just cuts messages far shorter than expected (1 CJK character = 3 bytes,
// so cutting at 4096 bytes leaves only about 1365 characters), so both functions must be kept and chosen per channel.
func TruncateRunes(s string, max int) string {
	if max <= 0 {
		return s
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	if max <= 1 {
		return string(runes[:max])
	}
	return string(runes[:max-1]) + ellipsis
}

// TruncateHTML truncates an HTML fragment by character count while guaranteeing no half-cut tags.
//
// Truncating HTML by characters directly can produce broken tags like `<a href="htt`, which platform parsers either
// reject outright or use to swallow the following body as an attribute value. The approach here: truncate by characters first,
// then check whether the tail has an unclosed `<`, and if so step back to before it.
//
// No tag balancing (adding </b> and the like): Telegram's HTML parser closes unclosed tags automatically,
// while implementing balancing ourselves would mean handling quotes in attributes, comments and self-closing tags, a cost out of proportion to the benefit.
func TruncateHTML(s string, max int) string {
	if max <= 0 || len([]rune(s)) <= max {
		return s
	}
	cut := TruncateRunes(s, max)
	// If the tail is a fragment starting with `<` (no `>` after the last `<`), step back to before the `<`.
	if lt := strings.LastIndex(cut, "<"); lt >= 0 && !strings.Contains(cut[lt:], ">") {
		cut = cut[:lt]
	}
	// If the tail is a cut-off HTML entity (e.g. `&amp;` cut to `&amp`), step back as well.
	// An entity fragment can get the **whole message** rejected by a strict entity parser; a digest message exceeding
	// the length limit is common enough that it is not worth losing the whole notification over this.
	if amp := strings.LastIndex(cut, "&"); amp >= 0 && !strings.Contains(cut[amp:], ";") {
		cut = cut[:amp]
	}
	return cut
}

// packItemCount computes how many items fit **whole** within the budget, so digest messages are packed item by item.
//
// Why pack whole items instead of rendering everything and truncating: truncation makes the trailing items vanish,
// while their delivery records are still marked as delivered; it shows neither in the message nor in delivery history,
// and the findings are simply lost. With whole-item packing, items that don't fit stay in the database for the next batch,
// and the kept value the caller receives is the number of items this message actually delivered.
//
// Parameters: maxSize<=0 means no limit; reserve is the amount reserved for the message header/footer;
// size does the measuring (platforms differ: WeCom/DingTalk count bytes, Telegram counts characters;
// the wrong unit raises no error, it just squeezes CJK messages far below the limit);
// render renders item idx into its actual text; length varies with content and cannot be estimated.
//
// Returns at least 1 (as long as there are items). Even a single extremely long item must be sent, with the caller's
// final truncation as the fallback, otherwise one oversized finding would block the whole batch forever.
func packItemCount(items []Item, maxSize, reserve int, footer string, size func(string) int, render func(Item, int) string) int {
	if maxSize <= 0 {
		return len(items)
	}
	budget := maxSize - reserve - size(footer)
	if budget < 0 {
		budget = 0
	}
	used := 0
	for i, it := range items {
		used += size(render(it, i))
		if used > budget && i > 0 {
			return i
		}
	}
	return len(items)
}

// byteSize / runeSize are the two measuring units for packItemCount, named to avoid bare
// func(s string) int closures at call sites, which make it hard to tell at a glance which unit is used.
func byteSize(s string) int { return len(s) }
func runeSize(s string) int { return utf8.RuneCountInString(s) }

// assetLine renders the asset list as one line of display text, omitting the rest beyond limit and noting the total.
// One finding may be anchored to dozens of assets; listing them all would blow up the message.
func assetLine(assets []string, limit int) string {
	if len(assets) == 0 {
		return ""
	}
	if limit <= 0 || len(assets) <= limit {
		return strings.Join(assets, ", ")
	}
	return strings.Join(assets[:limit], ", ") + " and more (" + itoa(len(assets)) + " total)"
}

// itoa is a short alias for strconv.Itoa, used only to build display text and avoid importing strconv everywhere.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
