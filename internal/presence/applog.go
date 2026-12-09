package presence

import "github.com/lakshanir8/applog-win/applog"

// The fixed-vocabulary app log, the Mac AppLog counterpart (SPEC 13): the engine and the pipeline report
// outcomes here, and applog writes them to app.log and the Application event log. A nil Sink logs nothing.

// logCode maps a store failure onto the failure words of SPEC 4.6, never the failure's own text.
func logCode(k FailureKind) applog.Code {
	switch k {
	case FailBusy:
		return applog.CodeBusy
	case FailFull:
		return applog.CodeDiskFull
	case FailInvalid:
		return applog.CodeInvalid
	case FailNewerSchema:
		return applog.CodeNewerSchema
	default: // FailIO
		return applog.CodeOther
	}
}

// logPresence records one outcome when the sink is set.
func logPresence(s applog.Sink, op applog.Operation, o applog.Outcome, millis int) {
	if s != nil {
		s.Log(applog.NewRecord(applog.CatPresence, op, o, millis))
	}
}
