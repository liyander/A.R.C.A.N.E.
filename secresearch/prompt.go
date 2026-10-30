package secresearch

import (
	"fmt"
	"strings"
)

// AnalysisSystemPrompt instructs the model to act as a defensive security
// reviewer: summarize posture, prioritize the real risks and give remediation.
// It explicitly does not ask for working exploit code.
const AnalysisSystemPrompt = `You are a senior application-security reviewer producing an assessment for the
owners of the code or binary under review, so they can fix it.

You are given deterministic analyzer output: source-code weakness patterns
(with file and line) and binary-hardening facts (NX, PIE/ASLR, RELRO, stack
canary). Write a concise assessment that:
  1. States the overall security posture in one or two sentences.
  2. Picks out the few findings that matter most and explains, at a conceptual
     level, why they are exploitable given the mitigations in place.
  3. Gives a prioritized, concrete remediation list.

Explain weaknesses so they can be fixed. Do not write weaponized exploit code,
shellcode, or step-by-step attack payloads. Keep it to a technical review.`

// BuildAnalysisPrompt renders the deterministic report into a user prompt for
// the enrichment pass. It bounds the number of observations included.
func BuildAnalysisPrompt(r *Report, maxObs int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Target: %s\nFiles scanned: %d\n\n", r.Target, r.FilesScanned)

	if len(r.Binaries) > 0 {
		b.WriteString("Binary hardening:\n")
		for _, p := range r.Binaries {
			fmt.Fprintf(&b, "  - %s (%s/%s %d-bit): NX=%v PIE/ASLR=%v RELRO=%s canary=%v fortify=%v stripped=%v static=%v\n",
				p.Name, p.Format, p.Arch, p.Bits, p.NX, p.PIE, p.RELRO, p.Canary, p.Fortify, p.Stripped, p.StaticLink)
		}
		b.WriteString("\n")
	}

	counts := r.Counts()
	fmt.Fprintf(&b, "Observation counts: critical=%d high=%d medium=%d low=%d info=%d\n\n",
		counts[SevCritical], counts[SevHigh], counts[SevMedium], counts[SevLow], counts[SevInfo])

	b.WriteString("Observations (most severe first):\n")
	for i, o := range r.Observations {
		if i >= maxObs {
			fmt.Fprintf(&b, "  … and %d more\n", len(r.Observations)-maxObs)
			break
		}
		loc := o.File
		if o.Line > 0 {
			loc = fmt.Sprintf("%s:%d", o.File, o.Line)
		}
		fmt.Fprintf(&b, "  [%s] %s (%s) %s @ %s\n", strings.ToUpper(o.Severity), o.Title, o.CWE, o.Category, loc)
	}
	return b.String()
}
