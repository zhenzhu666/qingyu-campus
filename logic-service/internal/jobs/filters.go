package jobs

import (
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
	pb "jobportal/api/v1"
)

// query already includes the caller's visibility/ownership predicate. Clone it
// before applying filters so dashboard counts and city options remain stable.
func overview(query *gorm.DB, student bool, out *pb.JobList) error {
	unavailable := status.Error(codes.Unavailable, "database unavailable")
	if student {
		if err := query.Session(&gorm.Session{}).Distinct("city").Order("city").Pluck("city", &out.Cities).Error; err != nil {
			return unavailable
		}
		return nil
	}
	var jobs struct{ Total, OpenCount int64 }
	if err := query.Session(&gorm.Session{}).Select("COUNT(*) AS total, COUNT(CASE WHEN status='OPEN' THEN 1 END) AS open_count").Scan(&jobs).Error; err != nil {
		return unavailable
	}
	var apps struct{ Received, Pending int64 }
	if err := query.Session(&gorm.Session{}).Joins("JOIN applications a ON a.job_id=jobs.id").
		Select("COUNT(*) AS received, COUNT(CASE WHEN a.status='SUBMITTED' THEN 1 END) AS pending").Scan(&apps).Error; err != nil {
		return unavailable
	}
	out.JobCount, out.OpenCount, out.Received, out.Pending = jobs.Total, jobs.OpenCount, apps.Received, apps.Pending
	return nil
}

// Titles are the only source of job families in the original assignment.
// Priority keeps a title like 数据开发工程师 in one family.
const category = `CASE
 WHEN title REGEXP '前端|前台开发|网页开发' THEN '前端'
 WHEN title REGEXP '数据|分析师|商业智能' THEN '数据'
 WHEN title REGEXP '测试|质量保障' THEN '测试'
 WHEN title REGEXP '后端|服务端|后台开发' THEN '后端'
 WHEN title REGEXP '产品|运营' THEN '产品运营'
 WHEN title REGEXP '设计|交互' THEN '设计'
 ELSE '其他' END`

func filter(q *gorm.DB, in *pb.ListRequest, student bool) (*gorm.DB, error) {
	invalid := status.Error(codes.InvalidArgument, "invalid job filter")
	if len(in.Q) > 400 || len(in.City) > 160 || len(in.Category) > 40 {
		return nil, invalid
	}
	if text := strings.TrimSpace(in.Q); text != "" {
		// LOCATE treats % and _ from user input as literal characters.
		q = q.Where("LOCATE(?, CONCAT_WS(' ',title,requirements,description)) > 0", text)
	}
	if student {
		if in.City != "" {
			q = q.Where("city=?", in.City)
		}
		if in.Category != "" {
			q = q.Where(category+" = ?", in.Category)
		}
	} else if in.Status != "" {
		switch in.Status {
		case "OPEN", "CLOSED", "DRAFT":
			q = q.Where("status=?", in.Status)
		default:
			return nil, invalid
		}
	}
	switch in.Sort {
	case "", "new":
		return q.Order("id DESC"), nil
	case "updated":
		return q.Order("updated_at DESC,id DESC"), nil
	case "old":
		return q.Order("id ASC"), nil
	default:
		return nil, invalid
	}
}
