package routes

import (
	"net/http"

	"github.com/berbagibitesjogja/core-system/internal/handler"
)

func AttendanceRoutes(mux *http.ServeMux, routerCfg RouterConfig, mw RouteMiddlewares) {
	attendanceHandler := handler.NewAttendanceHandler(routerCfg.Pool, routerCfg.Config)

	mux.Handle("GET /api/v1/donations/{id}/attendances", mw.OperationalOnly(http.HandlerFunc(attendanceHandler.ListHeroAttendancesHandler)))
	mux.Handle("POST /api/v1/donations/{id}/attendances/check-in-code", mw.OperationalOnly(http.HandlerFunc(attendanceHandler.MarkHeroAttendanceByCodeHandler)))
	mux.Handle("POST /api/v1/donations/{id}/attendances/{attendance_id}", mw.OperationalOnly(http.HandlerFunc(attendanceHandler.MarkHeroAttendanceHandler)))
	mux.Handle("GET /api/v1/donations/{id}/war-slots/{slot_id}/attendances", mw.CoreOnly(http.HandlerFunc(attendanceHandler.ListStaffAttendancesHandler)))
	mux.Handle("POST /api/v1/donations/{id}/war-slots/{slot_id}/attendances/{staff_attendance_id}", mw.CoreOnly(http.HandlerFunc(attendanceHandler.MarkStaffAttendanceHandler)))
	mux.Handle("GET /api/v1/users/{id}/bans", mw.CoreOnly(http.HandlerFunc(attendanceHandler.ListUserBansHandler)))
	mux.Handle("POST /api/v1/users/{id}/bans", mw.CoreOnly(http.HandlerFunc(attendanceHandler.CreateManualBanHandler)))
	mux.Handle("POST /api/v1/bans/{id}/lift", mw.CoreOnly(http.HandlerFunc(attendanceHandler.LiftBanHandler)))
}
