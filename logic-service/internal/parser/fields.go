package parser

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

type Fields struct {
	Name      string `json:"name"`
	Phone     string `json:"phone"`
	Email     string `json:"email"`
	School    string `json:"school"`
	Major     string `json:"major"`
	Education string `json:"education"`
	Skills    string `json:"skills"`
	Projects  string `json:"projects"`
}

var (
	email    = regexp.MustCompile(`[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`)
	mobile   = regexp.MustCompile(`(?:^|[^0-9])((?:\+?86[ -]?)?[0-9]{3}[ -]?[0-9]{4}[ -]?[0-9]{4})(?:[^0-9]|$)`)
	names    = regexp.MustCompile(`^[\p{Han}·]{2,5}$`)
	schools  = regexp.MustCompile(`[\p{Han}]{2,24}(?:大学|学院|学校)`)
	labels   = regexp.MustCompile(`(?:^|[\s|｜,，;；])((?:姓\s*名|毕业院校|所在院校|学校|院校|所学专业|专业|电子邮箱|邮箱|手机号码|手机号|手机|联系电话|联系方式|电话|Email|E-mail))\s*[:：]\s*`)
	sections = regexp.MustCompile(`^(教育经历|教育背景|教育信息|技能清单|专业技能|技能特长|技能|技术栈|项目经验|项目经历|实习经历|工作经历|自我评价|个人信息|基本信息|获奖经历|样本说明)(?:[：:]\s*(.*))?$`)
)

func ParseFields(text string) (Fields, []string) {
	var fields Fields
	if strings.TrimSpace(text) == "" {
		return fields, []string{"未提取到文字，请手工补录或上传含文字层的简历。"}
	}
	fields.Email = email.FindString(text)
	if m := mobile.FindStringSubmatch(text); m != nil {
		fields.Phone = strings.NewReplacer(" ", "", "-", "").Replace(m[1])
	}
	var section *string
	var pending string
	lines := strings.Split(strings.ReplaceAll(text, "\r", ""), "\n")
	for n, raw := range lines {
		line := strings.TrimSpace(strings.ReplaceAll(raw, "　", " "))
		if line == "" {
			continue
		}
		if m := sections.FindStringSubmatch(line); m != nil {
			pending = ""
			switch m[1] {
			case "教育经历", "教育背景", "教育信息":
				section = &fields.Education
			case "技能清单", "专业技能", "技能特长", "技能", "技术栈":
				section = &fields.Skills
			case "项目经验", "项目经历":
				section = &fields.Projects
			default:
				section = nil
			}
			if section != nil && m[2] != "" {
				appendLine(section, m[2])
			}
			continue
		}
		if pending != "" {
			line = pending + "：" + line
			pending = ""
		}
		// Table cells from DOCX can arrive as separate paragraphs. PDF columns
		// usually arrive separated by spaces instead.
		parts := strings.Fields(line)
		if len(parts) == 0 {
			continue
		}
		switch parts[0] {
		case "姓名", "学校", "院校", "毕业院校", "所学专业", "专业", "手机", "邮箱", "电话":
			if len(parts) == 1 {
				pending = parts[0]
				continue
			}
			line = parts[0] + "：" + strings.TrimSpace(strings.TrimPrefix(line, parts[0]))
		}
		matches := labels.FindAllStringSubmatchIndex(line, -1)
		for i, m := range matches {
			end := len(line)
			if i+1 < len(matches) {
				end = matches[i+1][0]
			}
			value := strings.TrimSpace(line[m[1]:end])
			key := strings.ReplaceAll(line[m[2]:m[3]], " ", "")
			if value == "" {
				pending = key
				continue
			}
			switch key {
			case "姓名":
				fields.Name = value
			case "学校", "毕业院校", "所在院校", "院校":
				fields.School = value
			case "专业", "所学专业":
				fields.Major = value
			}
		}
		if len(matches) > 0 {
			continue
		}
		if n <= 2 && section == nil && fields.Name == "" && names.MatchString(parts[0]) &&
			!strings.Contains(parts[0], "简历") && !strings.Contains(parts[0], "求职") && !strings.Contains(parts[0], "信息") && !strings.Contains(parts[0], "工程师") && !strings.Contains(parts[0], "大学") {
			if len(parts) == 1 || strings.Contains(line, "实习") || strings.Contains(line, "开发") || strings.Contains(line, "求职") {
				fields.Name = parts[0]
			}
		}
		if fields.School == "" && (section == &fields.Education || section == nil) {
			fields.School = schools.FindString(line)
		}
		if section != nil {
			appendLine(section, line)
		}
	}
	warnings := []string{}
	for _, v := range []struct {
		s     *string
		limit int
	}{{&fields.Name, 80}, {&fields.Phone, 32}, {&fields.Email, 254}, {&fields.School, 160}, {&fields.Major, 160}, {&fields.Skills, 4000}, {&fields.Education, 4000}, {&fields.Projects, 8000}} {
		if utf8.RuneCountInString(*v.s) > v.limit {
			*v.s = string([]rune(*v.s)[:v.limit])
			warnings = append(warnings, "部分内容过长，已截取，请对照原件核对。")
		}
	}
	if fields.Name == "" {
		warnings = append(warnings, "未识别姓名，请补充。")
	}
	if fields.Phone == "" && fields.Email == "" {
		warnings = append(warnings, "请补充手机或邮箱。")
	}
	return fields, warnings
}
func appendLine(dst *string, s string) {
	if len(*dst) > 32000 {
		return
	}
	if *dst != "" {
		*dst += "\n"
	}
	*dst += s
}
