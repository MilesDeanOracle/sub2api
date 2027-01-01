package service

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type FundReminderMessage struct {
	Subject string `json:"subject"`
	HTML    string `json:"html"`
}

var fundTemplateToken = regexp.MustCompile(`\{\{[^{}]*\}\}`)

func validateFundTemplate(c FundReminderConfig) error {
	for _, field := range []string{c.Subject, c.Body} {
		for _, token := range fundTemplateToken.FindAllString(field, -1) {
			switch token {
			case "{{time}}", "{{mode}}", "{{count}}", "{{threshold}}", "{{summary}}", "{{results}}":
			default:
				return fundBadRequest("邮件模板包含不支持的变量")
			}
		}
		rest := fundTemplateToken.ReplaceAllString(field, "")
		if strings.Contains(rest, "{{") || strings.Contains(rest, "}}") {
			return fundBadRequest("邮件模板变量格式错误")
		}
	}
	if strings.Contains(c.Subject, "{{results}}") || strings.Count(c.Body, "{{results}}") > 1 {
		return fundBadRequest("检测明细只能在正文中使用一次")
	}
	return nil
}

func PreviewFundReminder(c FundReminderConfig) (FundReminderMessage, error) {
	c.Enabled = false
	c.Recipients = nil
	if err := c.validate(); err != nil {
		return FundReminderMessage{}, err
	}
	amount := 12.34
	rows := []OperationsBalance{
		{BaseURL: "https://api.example.com", Alias: "示例主站", AccountName: "代表 A", Balance: &amount, Unit: "USD", Status: "ok"},
		{BaseURL: "https://relay.example.com", AccountName: "代表 B", Status: "failed", HTTPStatus: 401},
	}
	if c.Mode == "threshold" && !fundAlert(rows[0], c.Threshold) {
		rows = rows[1:]
	}
	return renderFundEmail(c, rows, time.Now(), false), nil
}

func fundBalanceText(row OperationsBalance) string {
	if row.Status == "ok" && row.Balance != nil {
		return fmt.Sprintf("%.4f %s", *row.Balance, row.Unit)
	}
	if row.HTTPStatus >= 400 {
		return fmt.Sprintf("探测失败 · HTTP %d", row.HTTPStatus)
	}
	switch row.Error {
	case "invalid_api_key":
		return "探测失败 · Key 无效"
	case "no_balance":
		return "探测失败 · 未返回余额"
	case "invalid_base_url":
		return "探测失败 · 地址无效"
	}
	return "探测失败"
}

func renderFundEmail(c FundReminderConfig, rows []OperationsBalance, now time.Time, test bool) FundReminderMessage {
	mode := "定期报告"
	if c.Mode == "threshold" {
		mode = "阈值告警"
	}
	threshold := strconv.FormatFloat(c.Threshold, 'f', -1, 64)
	var table strings.Builder
	table.WriteString(`<table cellpadding="10" style="border-collapse:collapse;width:100%;font-size:14px;text-align:left"><thead style="background:#f1f5f9"><tr><th>上游别名 / 地址</th><th>代表账号</th><th>余额 / 剩余额度</th></tr></thead><tbody>`)
	failed, low := 0, 0
	for _, row := range rows {
		color := "#0f172a"
		if row.Status != "ok" || row.Balance == nil {
			failed++
			color = "#b45309"
		} else if c.Mode == "threshold" && *row.Balance < c.Threshold {
			low++
			color = "#dc2626"
		}
		name := html.EscapeString(row.BaseURL)
		if row.Alias != "" {
			name = "<strong>" + html.EscapeString(row.Alias) + "</strong><br>" + name
		}
		fmt.Fprintf(&table, `<tr style="border-bottom:1px solid #e2e8f0"><td>%s</td><td>%s</td><td style="color:%s">%s</td></tr>`,
			name, html.EscapeString(row.AccountName), color, html.EscapeString(fundBalanceText(row)))
	}
	table.WriteString("</tbody></table>")
	summary := fmt.Sprintf("共 %d 个上游，探测失败 %d 个。", len(rows), failed)
	if c.Mode == "threshold" {
		summary = fmt.Sprintf("低于阈值 %s 的上游 %d 个，探测失败 %d 个。", threshold, low, failed)
	}
	replace := strings.NewReplacer("{{mode}}", mode, "{{time}}", now.Format("2006-01-02 15:04:05 MST"), "{{count}}", strconv.Itoa(len(rows)), "{{threshold}}", threshold, "{{summary}}", summary)
	subject := replace.Replace(c.Subject)
	body := strings.ReplaceAll(html.EscapeString(replace.Replace(c.Body)), "\n", "<br>")
	if !strings.Contains(body, "{{results}}") {
		body += "<br><br>{{results}}"
	}
	body = strings.Replace(body, "{{results}}", table.String(), 1)
	if test {
		subject = "【测试】" + subject
		body = "测试邮件 · 以下为所选代表账号的全部实时结果。<br><br>" + body
	}
	return FundReminderMessage{Subject: subject, HTML: `<div style="font-family:sans-serif;color:#334155;line-height:1.65;overflow-wrap:anywhere">` + body + "</div>"}
}
