package adapters

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/shinerio/skillflow/core/mcpcatalog/app/port/gateway"
	"github.com/shinerio/skillflow/core/mcpcatalog/domain"
	"github.com/shinerio/skillflow/core/platform/configfile"
)

type CodexTOMLAdapter struct{}

func NewCodexTOMLAdapter() *CodexTOMLAdapter {
	return &CodexTOMLAdapter{}
}

type tomlSegment struct {
	isMCP      bool
	serverName string
	subTable   string
	lines      []string
}

func (a *CodexTOMLAdapter) ReadServers(configPath string) ([]domain.ObservedAgentServer, error) {
	if strings.TrimSpace(configPath) == "" {
		return nil, nil
	}
	var out []domain.ObservedAgentServer
	err := configfile.WithPathLock(configPath, func() error {
		segments, exists, err := readAndParseCodexTOML(configPath)
		if err != nil || !exists {
			return err
		}
		out = extractObservedServersFromTOMLSegments(segments)
		return nil
	})
	return out, err
}

func (a *CodexTOMLAdapter) ApplyServers(req gateway.ApplyRequest) (*gateway.ApplyResult, error) {
	if strings.TrimSpace(req.ConfigPath) == "" {
		return nil, fmt.Errorf("agent %s has no MCP config path configured", req.AgentName)
	}
	var res *gateway.ApplyResult
	err := configfile.WithPathLock(req.ConfigPath, func() error {
		segments, _, err := readAndParseCodexTOML(req.ConfigPath)
		if err != nil {
			return err
		}
		existingNames := map[string]bool{}
		for _, seg := range segments {
			if seg.isMCP && seg.serverName != "" {
				existingNames[seg.serverName] = true
			}
		}

		plan := buildReconcilePlan(existingNames, req)
		res = &gateway.ApplyResult{
			ManagedServers: plan.NextManaged,
			Conflicts:      plan.Conflicts,
		}
		if req.DryRun || !plan.HasFileChanges {
			return nil
		}

		deleteSet := toSet(plan.ToDelete)
		writeMap := make(map[string]domain.ResolvedMCPServer, len(plan.ToWrite))
		for _, srv := range plan.ToWrite {
			writeMap[srv.Name] = srv
		}

		emitted := map[string]bool{}
		var nextSegments []tomlSegment
		for _, seg := range segments {
			if !seg.isMCP {
				nextSegments = append(nextSegments, seg)
				continue
			}
			if deleteSet[seg.serverName] {
				continue
			}
			if srv, shouldWrite := writeMap[seg.serverName]; shouldWrite {
				if !emitted[srv.Name] {
					nextSegments = append(nextSegments, tomlSegment{
						isMCP:      true,
						serverName: srv.Name,
						lines:      renderCodexMCPBlock(srv),
					})
					emitted[srv.Name] = true
				}
				// Drop old main/subtable segments for this rewritten server.
				continue
			}
			nextSegments = append(nextSegments, seg)
		}

		for _, srv := range plan.ToWrite {
			if emitted[srv.Name] {
				continue
			}
			nextSegments = append(nextSegments, tomlSegment{
				isMCP:      true,
				serverName: srv.Name,
				lines:      renderCodexMCPBlock(srv),
			})
			emitted[srv.Name] = true
		}

		rendered := joinTOMLSegments(nextSegments)
		return configfile.WriteAtomicWithBackup(req.ConfigPath, []byte(rendered), req.BackupDir, req.AgentName, 0o600)
	})
	return res, err
}

func (a *CodexTOMLAdapter) RemoveServer(configPath, backupDir, agentName, serverName string) (bool, error) {
	if strings.TrimSpace(configPath) == "" {
		return false, fmt.Errorf("agent %s has no MCP config path configured", agentName)
	}
	removed := false
	err := configfile.WithPathLock(configPath, func() error {
		segments, exists, err := readAndParseCodexTOML(configPath)
		if err != nil || !exists {
			return err
		}
		var nextSegments []tomlSegment
		for _, seg := range segments {
			if seg.isMCP && seg.serverName == serverName {
				removed = true
				continue
			}
			nextSegments = append(nextSegments, seg)
		}
		if !removed {
			return nil
		}
		rendered := joinTOMLSegments(nextSegments)
		return configfile.WriteAtomicWithBackup(configPath, []byte(rendered), backupDir, agentName, 0o600)
	})
	return removed, err
}

func readAndParseCodexTOML(configPath string) ([]tomlSegment, bool, error) {
	data, err := os.ReadFile(configPath)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read %s: %w", configPath, err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if strings.TrimSpace(text) == "" {
		return nil, true, nil
	}
	if err := validateTOMLStructure(text); err != nil {
		return nil, true, fmt.Errorf("parse %s (refusing to overwrite malformed TOML): %w", configPath, err)
	}
	return splitTOMLIntoSegments(text), true, nil
}

// validateTOMLStructure ensures strings, brackets, braces, and table headers are structurally valid.
func validateTOMLStructure(text string) error {
	lines := strings.Split(text, "\n")
	bracketDepth := 0
	braceDepth := 0
	inMultilineBasic := false
	inMultilineLiteral := false

	for lineNum, line := range lines {
		i := 0
		if !inMultilineBasic && !inMultilineLiteral && bracketDepth == 0 && braceDepth == 0 {
			trimmed := stripTOMLComment(strings.TrimSpace(line))
			if strings.HasPrefix(trimmed, "[") {
				if strings.HasPrefix(trimmed, "[[") {
					if !strings.HasSuffix(trimmed, "]]") || len(strings.TrimSpace(trimmed[2:len(trimmed)-2])) == 0 {
						return fmt.Errorf("line %d: invalid array-of-tables header", lineNum+1)
					}
				} else {
					if !strings.HasSuffix(trimmed, "]") || len(strings.TrimSpace(trimmed[1:len(trimmed)-1])) == 0 {
						return fmt.Errorf("line %d: invalid table header", lineNum+1)
					}
				}
				continue
			}
		}

		for i < len(line) {
			if inMultilineBasic {
				if strings.HasPrefix(line[i:], `"""`) {
					inMultilineBasic = false
					i += 3
					continue
				}
				if line[i] == '\\' && i+1 < len(line) {
					i += 2
					continue
				}
				i++
				continue
			}
			if inMultilineLiteral {
				if strings.HasPrefix(line[i:], `'''`) {
					inMultilineLiteral = false
					i += 3
					continue
				}
				i++
				continue
			}

			if strings.HasPrefix(line[i:], `"""`) {
				inMultilineBasic = true
				i += 3
				continue
			}
			if strings.HasPrefix(line[i:], `'''`) {
				inMultilineLiteral = true
				i += 3
				continue
			}
			ch := line[i]
			if ch == '#' {
				break
			}
			if ch == '"' {
				i++
				closed := false
				for i < len(line) {
					if line[i] == '\\' && i+1 < len(line) {
						i += 2
						continue
					}
					if line[i] == '"' {
						closed = true
						i++
						break
					}
					i++
				}
				if !closed {
					return fmt.Errorf("line %d: unterminated double-quoted string", lineNum+1)
				}
				continue
			}
			if ch == '\'' {
				i++
				closed := false
				for i < len(line) {
					if line[i] == '\'' {
						closed = true
						i++
						break
					}
					i++
				}
				if !closed {
					return fmt.Errorf("line %d: unterminated single-quoted string", lineNum+1)
				}
				continue
			}
			switch ch {
			case '[':
				bracketDepth++
			case ']':
				bracketDepth--
				if bracketDepth < 0 {
					return fmt.Errorf("line %d: unexpected ']'", lineNum+1)
				}
			case '{':
				braceDepth++
			case '}':
				braceDepth--
				if braceDepth < 0 {
					return fmt.Errorf("line %d: unexpected '}'", lineNum+1)
				}
			}
			i++
		}
	}
	if inMultilineBasic || inMultilineLiteral {
		return fmt.Errorf("unterminated multiline string")
	}
	if bracketDepth != 0 || braceDepth != 0 {
		return fmt.Errorf("unbalanced brackets or braces")
	}
	return nil
}

func splitTOMLIntoSegments(text string) []tomlSegment {
	lines := strings.Split(text, "\n")
	// Drop trailing empty line caused by final '\n' so we normalize trailing newline on join.
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	var segments []tomlSegment
	var cur tomlSegment
	hasCur := false

	bracketDepth := 0
	braceDepth := 0
	inMLBasic := false
	inMLLiteral := false

	flush := func() {
		if !hasCur {
			return
		}
		// Trim trailing blank lines inside MCP segments so joining stays tidy.
		if cur.isMCP {
			for len(cur.lines) > 0 && strings.TrimSpace(cur.lines[len(cur.lines)-1]) == "" {
				cur.lines = cur.lines[:len(cur.lines)-1]
			}
		}
		if len(cur.lines) > 0 {
			segments = append(segments, cur)
		}
		cur = tomlSegment{}
		hasCur = false
	}

	for _, line := range lines {
		atTopExpr := !inMLBasic && !inMLLiteral && bracketDepth == 0 && braceDepth == 0
		if atTopExpr {
			if headerInner, isArrayTable, ok := parseTOMLTableHeaderLine(line); ok {
				if !isArrayTable {
					if srvName, subTable, isMCP := parseMCPTablePath(headerInner); isMCP {
						flush()
						cur = tomlSegment{
							isMCP:      true,
							serverName: srvName,
							subTable:   subTable,
							lines:      []string{line},
						}
						hasCur = true
						continue
					}
				}
				// Switching to a non-MCP table.
				if hasCur && cur.isMCP {
					flush()
				}
				if !hasCur {
					cur = tomlSegment{lines: []string{line}}
					hasCur = true
				} else {
					cur.lines = append(cur.lines, line)
				}
				continue
			}
		}

		if !hasCur {
			cur = tomlSegment{lines: []string{line}}
			hasCur = true
		} else {
			cur.lines = append(cur.lines, line)
		}
		advanceTOMLDepth(line, &bracketDepth, &braceDepth, &inMLBasic, &inMLLiteral)
	}
	flush()
	return segments
}

func advanceTOMLDepth(line string, bracketDepth, braceDepth *int, inMLBasic, inMLLiteral *bool) {
	for i := 0; i < len(line); {
		if *inMLBasic {
			if strings.HasPrefix(line[i:], `"""`) {
				*inMLBasic = false
				i += 3
				continue
			}
			if line[i] == '\\' && i+1 < len(line) {
				i += 2
				continue
			}
			i++
			continue
		}
		if *inMLLiteral {
			if strings.HasPrefix(line[i:], `'''`) {
				*inMLLiteral = false
				i += 3
				continue
			}
			i++
			continue
		}
		if strings.HasPrefix(line[i:], `"""`) {
			*inMLBasic = true
			i += 3
			continue
		}
		if strings.HasPrefix(line[i:], `'''`) {
			*inMLLiteral = true
			i += 3
			continue
		}
		ch := line[i]
		if ch == '#' {
			break
		}
		if ch == '"' {
			i++
			for i < len(line) {
				if line[i] == '\\' && i+1 < len(line) {
					i += 2
					continue
				}
				if line[i] == '"' {
					i++
					break
				}
				i++
			}
			continue
		}
		if ch == '\'' {
			i++
			for i < len(line) {
				if line[i] == '\'' {
					i++
					break
				}
				i++
			}
			continue
		}
		switch ch {
		case '[':
			*bracketDepth++
		case ']':
			if *bracketDepth > 0 {
				*bracketDepth--
			}
		case '{':
			*braceDepth++
		case '}':
			if *braceDepth > 0 {
				*braceDepth--
			}
		}
		i++
	}
}

func parseTOMLTableHeaderLine(line string) (inner string, isArray bool, ok bool) {
	trimmed := stripTOMLComment(strings.TrimSpace(line))
	if strings.HasPrefix(trimmed, "[[") && strings.HasSuffix(trimmed, "]]") {
		return strings.TrimSpace(trimmed[2 : len(trimmed)-2]), true, true
	}
	if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
		return strings.TrimSpace(trimmed[1 : len(trimmed)-1]), false, true
	}
	return "", false, false
}

func parseMCPTablePath(headerInner string) (serverName string, subTable string, ok bool) {
	rest := strings.TrimSpace(headerInner)
	if !strings.HasPrefix(rest, "mcp_servers") {
		return "", "", false
	}
	rest = strings.TrimSpace(strings.TrimPrefix(rest, "mcp_servers"))
	if !strings.HasPrefix(rest, ".") {
		return "", "", false
	}
	rest = strings.TrimSpace(rest[1:])
	key, tail, parsed := parseFirstTOMLKeySegment(rest)
	if !parsed || key == "" {
		return "", "", false
	}
	tail = strings.TrimSpace(tail)
	if tail == "" {
		return key, "", true
	}
	if strings.HasPrefix(tail, ".") {
		return key, strings.TrimSpace(tail[1:]), true
	}
	return "", "", false
}

func parseFirstTOMLKeySegment(s string) (key string, rest string, ok bool) {
	if len(s) == 0 {
		return "", "", false
	}
	if s[0] == '"' {
		for i := 1; i < len(s); i++ {
			if s[i] == '\\' && i+1 < len(s) {
				i++
				continue
			}
			if s[i] == '"' {
				unq, err := strconv.Unquote(s[:i+1])
				if err != nil {
					return "", "", false
				}
				return unq, s[i+1:], true
			}
		}
		return "", "", false
	}
	if s[0] == '\'' {
		for i := 1; i < len(s); i++ {
			if s[i] == '\'' {
				return s[1:i], s[i+1:], true
			}
		}
		return "", "", false
	}
	i := 0
	for i < len(s) && isBareTOMLKeyChar(s[i]) {
		i++
	}
	if i == 0 {
		return "", "", false
	}
	return s[:i], s[i:], true
}

func isBareTOMLKeyChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '-'
}

func formatTOMLKey(k string) string {
	if k == "" {
		return `""`
	}
	for i := 0; i < len(k); i++ {
		if !isBareTOMLKeyChar(k[i]) {
			return strconv.Quote(k)
		}
	}
	return k
}

func renderCodexMCPBlock(srv domain.ResolvedMCPServer) []string {
	lines := []string{fmt.Sprintf("[mcp_servers.%s]", formatTOMLKey(srv.Name))}
	if srv.Transport == domain.TransportStdio {
		lines = append(lines, fmt.Sprintf("command = %s", strconv.Quote(srv.Command)))
		if len(srv.Args) > 0 {
			quotedArgs := make([]string, 0, len(srv.Args))
			for _, arg := range srv.Args {
				quotedArgs = append(quotedArgs, strconv.Quote(arg))
			}
			lines = append(lines, fmt.Sprintf("args = [%s]", strings.Join(quotedArgs, ", ")))
		}
		if len(srv.Env) > 0 {
			lines = append(lines, fmt.Sprintf("env = %s", formatTOMLInlineStringMap(srv.Env)))
		}
	} else {
		lines = append(lines, fmt.Sprintf("url = %s", strconv.Quote(srv.URL)))
		if len(srv.Headers) > 0 {
			lines = append(lines, fmt.Sprintf("http_headers = %s", formatTOMLInlineStringMap(srv.Headers)))
		}
	}
	return lines
}

func formatTOMLInlineStringMap(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s = %s", formatTOMLKey(k), strconv.Quote(m[k])))
	}
	return "{ " + strings.Join(parts, ", ") + " }"
}

func joinTOMLSegments(segments []tomlSegment) string {
	if len(segments) == 0 {
		return ""
	}
	var out []string
	for idx, seg := range segments {
		if len(seg.lines) == 0 {
			continue
		}
		if idx > 0 && len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" && strings.TrimSpace(seg.lines[0]) != "" {
			out = append(out, "")
		}
		out = append(out, seg.lines...)
	}
	joined := strings.TrimRight(strings.Join(out, "\n"), "\n")
	if joined == "" {
		return ""
	}
	return joined + "\n"
}

func extractObservedServersFromTOMLSegments(segments []tomlSegment) []domain.ObservedAgentServer {
	byName := map[string]*domain.ObservedAgentServer{}
	var order []string

	ensure := func(name string) *domain.ObservedAgentServer {
		if existing, ok := byName[name]; ok {
			return existing
		}
		obs := &domain.ObservedAgentServer{
			Name:    name,
			Enabled: true,
		}
		byName[name] = obs
		order = append(order, name)
		return obs
	}

	for _, seg := range segments {
		if !seg.isMCP || seg.serverName == "" || len(seg.lines) <= 1 {
			continue
		}
		obs := ensure(seg.serverName)
		assignments := collectTOMLAssignments(seg.lines[1:])
		switch seg.subTable {
		case "":
			for _, kv := range assignments {
				switch kv.key {
				case "command":
					obs.Command = parseTOMLStringValue(kv.val)
				case "args":
					obs.Args = parseTOMLStringArrayValue(kv.val)
				case "url":
					obs.URL = parseTOMLStringValue(kv.val)
				case "enabled":
					obs.Enabled = !strings.EqualFold(strings.TrimSpace(kv.val), "false")
				case "env":
					mergeIntoMap(&obs.Env, parseTOMLInlineMapValue(kv.val))
				case "http_headers", "headers":
					mergeIntoMap(&obs.Headers, parseTOMLInlineMapValue(kv.val))
				}
			}
		case "env":
			m := make(map[string]string, len(assignments))
			for _, kv := range assignments {
				m[kv.key] = parseTOMLStringValue(kv.val)
			}
			mergeIntoMap(&obs.Env, m)
		case "http_headers", "headers":
			m := make(map[string]string, len(assignments))
			for _, kv := range assignments {
				m[kv.key] = parseTOMLStringValue(kv.val)
			}
			mergeIntoMap(&obs.Headers, m)
		}
	}

	sort.Strings(order)
	out := make([]domain.ObservedAgentServer, 0, len(order))
	for _, name := range order {
		obs := byName[name]
		if obs.URL != "" && obs.Command == "" {
			obs.Transport = domain.TransportHTTP
		} else if obs.Command != "" {
			obs.Transport = domain.TransportStdio
		} else {
			continue
		}
		out = append(out, *obs)
	}
	return out
}

type tomlKV struct {
	key string
	val string
}

func collectTOMLAssignments(lines []string) []tomlKV {
	var out []tomlKV
	var buf strings.Builder
	bracketDepth := 0
	braceDepth := 0
	inMLBasic := false
	inMLLiteral := false

	for _, rawLine := range lines {
		cleaned := rawLine
		if !inMLBasic && !inMLLiteral {
			cleaned = stripTOMLComment(rawLine)
		}
		if bracketDepth == 0 && braceDepth == 0 && !inMLBasic && !inMLLiteral && strings.TrimSpace(cleaned) == "" {
			continue
		}
		if buf.Len() > 0 {
			buf.WriteByte('\n')
		}
		buf.WriteString(cleaned)
		advanceTOMLDepth(rawLine, &bracketDepth, &braceDepth, &inMLBasic, &inMLLiteral)
		if bracketDepth == 0 && braceDepth == 0 && !inMLBasic && !inMLLiteral {
			stmt := strings.TrimSpace(buf.String())
			buf.Reset()
			key, tail, ok := parseFirstTOMLKeySegment(stmt)
			if !ok {
				continue
			}
			tail = strings.TrimSpace(tail)
			if !strings.HasPrefix(tail, "=") {
				continue
			}
			out = append(out, tomlKV{
				key: key,
				val: strings.TrimSpace(tail[1:]),
			})
		}
	}
	return out
}

func stripTOMLComment(line string) string {
	inDouble := false
	inSingle := false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if inDouble {
			if ch == '\\' && i+1 < len(line) {
				i++
				continue
			}
			if ch == '"' {
				inDouble = false
			}
			continue
		}
		if inSingle {
			if ch == '\'' {
				inSingle = false
			}
			continue
		}
		if ch == '"' {
			inDouble = true
			continue
		}
		if ch == '\'' {
			inSingle = true
			continue
		}
		if ch == '#' {
			return line[:i]
		}
	}
	return line
}

func parseTOMLStringValue(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) >= 2 && trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"' {
		if unq, err := strconv.Unquote(trimmed); err == nil {
			return unq
		}
	}
	if len(trimmed) >= 2 && trimmed[0] == '\'' && trimmed[len(trimmed)-1] == '\'' {
		return trimmed[1 : len(trimmed)-1]
	}
	return trimmed
}

func parseTOMLStringArrayValue(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "[") || !strings.HasSuffix(trimmed, "]") {
		return nil
	}
	inner := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
	if inner == "" {
		return nil
	}
	items := splitTopLevelComma(inner)
	out := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		out = append(out, parseTOMLStringValue(item))
	}
	return out
}

func parseTOMLInlineMapValue(raw string) map[string]string {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "{") || !strings.HasSuffix(trimmed, "}") {
		return nil
	}
	inner := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
	if inner == "" {
		return nil
	}
	items := splitTopLevelComma(inner)
	out := make(map[string]string, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		k, tail, ok := parseFirstTOMLKeySegment(item)
		if !ok {
			continue
		}
		tail = strings.TrimSpace(tail)
		if !strings.HasPrefix(tail, "=") {
			continue
		}
		out[k] = parseTOMLStringValue(strings.TrimSpace(tail[1:]))
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func splitTopLevelComma(s string) []string {
	var parts []string
	var cur strings.Builder
	inDouble := false
	inSingle := false
	depth := 0
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if inDouble {
			cur.WriteByte(ch)
			if ch == '\\' && i+1 < len(s) {
				i++
				cur.WriteByte(s[i])
				continue
			}
			if ch == '"' {
				inDouble = false
			}
			continue
		}
		if inSingle {
			cur.WriteByte(ch)
			if ch == '\'' {
				inSingle = false
			}
			continue
		}
		switch ch {
		case '"':
			inDouble = true
			cur.WriteByte(ch)
		case '\'':
			inSingle = true
			cur.WriteByte(ch)
		case '[', '{':
			depth++
			cur.WriteByte(ch)
		case ']', '}':
			depth--
			cur.WriteByte(ch)
		case ',':
			if depth == 0 {
				parts = append(parts, cur.String())
				cur.Reset()
				continue
			}
			cur.WriteByte(ch)
		default:
			cur.WriteByte(ch)
		}
	}
	if strings.TrimSpace(cur.String()) != "" {
		parts = append(parts, cur.String())
	}
	return parts
}

func mergeIntoMap(dst *map[string]string, src map[string]string) {
	if len(src) == 0 {
		return
	}
	if *dst == nil {
		*dst = make(map[string]string, len(src))
	}
	for k, v := range src {
		(*dst)[k] = v
	}
}
