package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"pitchlab/internal/clearing"
	"pitchlab/internal/exposure"
	"pitchlab/internal/quant"
	"pitchlab/internal/quotebook"
	"pitchlab/internal/reconcile"
	"pitchlab/internal/riskgate"
	"pitchlab/internal/stategraph"
)

const HeaderSurfaceSig = "X-PitchLab-Surface-Sig"

type frameGatewayCtxKey struct{}

func withFrameGateway(ctx context.Context) context.Context {
	return context.WithValue(ctx, frameGatewayCtxKey{}, true)
}

func fromFrameGateway(ctx context.Context) bool {
	v, _ := ctx.Value(frameGatewayCtxKey{}).(bool)
	return v
}

func (s *Server) requireFrameGatewayForBrowser(w http.ResponseWriter, r *http.Request) bool {
	if fromFrameGateway(r.Context()) || !isBrowserOriginRequest(r) {
		return true
	}
	writeJSON(w, http.StatusForbidden, map[string]any{
		"ok":   false,
		"code": "FRAME_GATEWAY_REQUIRED",
		"msg":  "请通过统一调度帧通道访问该视图",
	})
	return false
}

// computeResponseFrameSeal runs the 6-package relay chain coupled with the
// active frontend surface key, runtime execution epoch, and client surface
// signature so response frame seals are bound to both frontend and backend state.
func (s *Server) computeResponseFrameSeal(r *http.Request, payloadKind string, itemCount int) string {
	epoch := r.Header.Get(HeaderExecutionEpoch)
	if epoch == "" {
		epoch, _ = s.resolveExecutionEpoch(r)
	}
	routeTok := s.computeRouteToken(epoch)
	surfSig := strings.TrimSpace(r.Header.Get(HeaderSurfaceSig))
	surfKey := quant.ActiveSurfaceRuntimeKey()
	seed := fmt.Sprintf("frame|%s|%s|%s|%s|%d|%s", payloadKind, epoch, routeTok, surfSig, itemCount, surfKey)

	_, _, clrStep := clearing.ComputeTicketCombinations([]int{2}, 1, 1, seed)
	effNet, effAvail, tightened, expStep := exposure.ComputeEffectiveCapital(1000, 1000, 0, 0, 10, clrStep, seed)
	mb := quotebook.ComputePoissonGridAndMarginals(1.35, 1.05, quant.EffectiveDCRho(), quant.EffectiveCalibration().HalfGoalShare, -1, expStep, seed)
	_, _, rgStep := riskgate.ComputeBoundedStake(effNet, effAvail, 20, 0.05, tightened, mb.Step, seed)
	calSHA, _ := quant.VerifyCalibrationSeal()
	_, sgStep := stategraph.DeriveDurableRowSeal("matches", payloadKind, "frame", int64(itemCount+1), epoch, calSHA, surfKey, seed, rgStep)
	_, _, recStep := reconcile.FinalizeCalibratedBook(mb.SPF, mb.SPF, [3]float64{0.42, 0.28, 0.30}, 0.92, 0.14, 0.015, sgStep, seed)
	return recStep.StepToken
}

func encodeFramePayload(plain []byte, frameSeal, epoch, routeTok, surfaceSig, op string) string {
	out := make([]byte, len(plain))
	for off := 0; off < len(plain); off += 32 {
		blk := sha256.Sum256([]byte("pitchlab-frame-stream-v1|" + frameSeal + "|" + epoch + "|" + routeTok + "|" + surfaceSig + "|" + op + "|" + strconv.Itoa(off/32)))
		end := off + 32
		if end > len(plain) {
			end = len(plain)
		}
		for i := off; i < end; i++ {
			out[i] = plain[i] ^ blk[i-off]
		}
	}
	return base64.StdEncoding.EncodeToString(out)
}

type frameCaptureWriter struct {
	header http.Header
	code   int
	buf    bytes.Buffer
}

func (f *frameCaptureWriter) Header() http.Header         { return f.header }
func (f *frameCaptureWriter) WriteHeader(statusCode int)  { f.code = statusCode }
func (f *frameCaptureWriter) Write(b []byte) (int, error) { return f.buf.Write(b) }

func (s *Server) handleUnifiedFrame(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Op     string         `json:"op"`
		Params map[string]any `json:"params"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "帧请求格式错误")
		return
	}
	op := strings.ToLower(strings.TrimSpace(req.Op))
	if isBrowserOriginRequest(r) && strings.TrimSpace(r.Header.Get(HeaderSurfaceSig)) == "" {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"ok":   false,
			"code": "SURFACE_SIG_REQUIRED",
			"msg":  "缺少前端表面签名",
		})
		return
	}

	framedReq := r.WithContext(withFrameGateway(r.Context()))
	capW := &frameCaptureWriter{header: make(http.Header), code: http.StatusOK}
	switch op {
	case "bootstrap":
		s.handleBootstrap(capW, framedReq)
	case "packages":
		s.handleListPackages(capW, framedReq)
	case "tiers":
		s.handleListTiers(capW, framedReq)
	case "matches":
		s.handleListMatches(capW, framedReq)
	case "matches_status":
		s.handleCalendarStatus(capW, framedReq)
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok":   false,
			"code": "UNKNOWN_FRAME_OP",
			"msg":  "未注册的调度帧操作",
		})
		return
	}

	for k, vals := range capW.header {
		if strings.EqualFold(k, "Content-Length") {
			continue
		}
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	if capW.code != http.StatusOK {
		w.WriteHeader(capW.code)
		_, _ = w.Write(capW.buf.Bytes())
		return
	}

	epoch := w.Header().Get(HeaderExecutionEpoch)
	if epoch == "" {
		epoch, _ = s.resolveExecutionEpoch(r)
	}
	routeTok := w.Header().Get(HeaderRouteToken)
	if routeTok == "" {
		routeTok = s.computeRouteToken(epoch)
	}
	surfSig := strings.TrimSpace(r.Header.Get(HeaderSurfaceSig))
	plain := bytes.TrimSpace(capW.buf.Bytes())
	frameSeal := s.computeResponseFrameSeal(r, op, len(plain))
	frameData := encodeFramePayload(plain, frameSeal, epoch, routeTok, surfSig, op)

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"frameCodec": "v1",
		"op":         op,
		"frameSeal":  frameSeal,
		"frameData":  frameData,
	})
}
