package playback

import (
	"testing"

	"github.com/Silo-Server/silo-server/internal/playback/engine"
)

func engineVideoPolicy(key, mode string) AdminPolicy {
	return AdminPolicy{Engine: &EngineSnapshot{Trace: &engine.Trace{Winners: []engine.Winner{{Value: engine.Value{Key: key, Mode: mode}}}}}}
}
func TestEngineDimensions(t *testing.T) {
	for _, size := range [][2]int{{3840, 2160}, {2160, 3840}, {4000, 1080}, {1920, 1080}, {0, 0}} {
		in := bitratePolicyFixtureV3()
		in.Request = cellularCapDirectPlayRequestV3()
		in.Request.QualityPreference = QualityOriginalV3
		file := cellularCapFixtureFileV3(10000, size[0], size[1], "hevc", "1080p")
		in.RequestedFile, in.EffectiveFile = file, file
		in.CopyPolicy = engineVideoPolicy(engine.Dimensions, "1080p")
		result := PlanPlaybackV3(in)
		if size[0] == 0 {
			if result.Plan != nil {
				t.Fatal("resolution label accepted as proof")
			}
			continue
		}
		if result.Plan == nil {
			t.Fatalf("%v: %+v", size, result.Terminal)
		}
		if size[0] == 1920 {
			if result.PlayMethod != PlayDirect {
				t.Fatal("HD copy lost", result.PlayMethod)
			}
			continue
		}
		q := result.Plan.EffectiveRecipe
		if result.PlayMethod != PlayTranscode || q.Width == nil || q.Height == nil || max(*q.Width, *q.Height) > 1920 || min(*q.Width, *q.Height) > 1080 {
			t.Fatalf("%v: %v %+v", size, result.PlayMethod, q)
		}
		if *q.Height > 1080 || size[1]**q.Height > 1920*size[0] {
			t.Fatal("autorotated frame escapes cap", size, q)
		}
		in.Settings.TranscodeEnabled = false
		if PlanPlaybackV3(in).Plan != nil {
			t.Fatal("failed open")
		}
	}
}
func TestEngineCopyVeto(t *testing.T) {
	p := engineVideoPolicy(engine.VC1, "enabled")
	for _, codec := range []string{"vc1", "VC-1", "WVC1", "wmva", "h264", "hevc"} {
		file := cellularCapFixtureFileV3(5000, 1280, 720, codec, "720p")
		for _, delivery := range []DeliveryV3{DeliveryOriginalHTTPV3, DeliveryRemuxHLSV3, DeliveryRemuxProgressiveV3, DeliveryTranscodeHLSV3} {
			r := PlannerResultV3{Plan: &PlanV3{Delivery: delivery}, PlayMethod: PlayRemux, TargetVideoCodec: "copy", TranscodeAudio: true}
			if p.AllowsDelivery(file, r) != (codec == "h264" || codec == "hevc") {
				t.Fatal(codec, delivery)
			}
		}
	}
}

func TestEngineTargetedVC1(t *testing.T) {
	cfg := engine.Config{Enabled: true, Objects: []engine.Object{{ID: "codec", Name: "Compatibility", Enabled: true, Settings: []engine.Value{{Key: engine.VC1, Mode: "enabled"}}}}, Scopes: []engine.Branch{{Scope: engine.Scope{Type: "tv", Platform: "android"}, Links: []engine.Link{{ID: "link", Object: "codec", Order: 1, Enabled: true}}}}}
	in := bitratePolicyFixtureV3()
	req := cellularCapDirectPlayRequestV3()
	req.QualityPreference = QualityOriginalV3
	req.Capabilities.CodecsVideo = append(req.Capabilities.CodecsVideo, "vc1")
	req.Capabilities.CodecsVideoHardware = append(req.Capabilities.CodecsVideoHardware, "vc1")
	decode := req.Capabilities.VideoDecode[1]
	decode.Codec = "vc1"
	req.Capabilities.VideoDecode = append(req.Capabilities.VideoDecode, decode)
	for k, v := range req.ClientPlaybackContext.Deliveries {
		v.VideoCodecs = append(v.VideoCodecs, "vc1")
		req.ClientPlaybackContext.Deliveries[k] = v
	}
	in.Request = req
	for _, codec := range []string{"vc1", "h264"} {
		file := cellularCapFixtureFileV3(5000, 1280, 720, codec, "720p")
		file.VideoTracks[0].Level = 51
		in.RequestedFile, in.EffectiveFile = file, file
		in.CopyPolicy = AdminPolicy{}
		orig := PlanPlaybackV3(in)
		in.CopyPolicy = AdminPolicy{}.ApplyEngine(cfg, engine.Normalize(1, "", "phone", "android", "local"))
		if r := PlanPlaybackV3(in); r.PlayMethod != orig.PlayMethod || r.Plan == nil {
			t.Fatalf("unrelated client %s %v", codec, r.Terminal)
		}
		in.CopyPolicy = AdminPolicy{}.ApplyEngine(cfg, engine.Normalize(1, "", "tv", "android_tv", "local"))
		r := PlanPlaybackV3(in)
		if codec == "vc1" {
			if r.Plan == nil || r.PlayMethod != PlayTranscode || r.TargetVideoCodec != "h264" {
				t.Fatalf("VC-1 route %s %s %+v", r.PlayMethod, r.TargetVideoCodec, r.Terminal)
			}
			in.Settings.TranscodeEnabled = false
			if PlanPlaybackV3(in).Plan != nil {
				t.Fatal("unsafe fallback")
			}
			in.Settings.TranscodeEnabled = true
		} else if r.PlayMethod != PlayDirect {
			t.Fatal("AVC copy lost", r.PlayMethod, r.Terminal)
		}
	}
}

func TestEngineManualAndRotated(t *testing.T) {
	p := engineVideoPolicy(engine.Dimensions, "1080p")
	q := QualityResultV3{Height: 480, Width: 854}
	if !p.boundFrame(&q, SourceDescriptorV3{Width: 3840, Height: 2160}) || q.Height > 480 {
		t.Fatal(q)
	}
	file := cellularCapFixtureFileV3(5000, 2160, 3840, "hevc", "2160p")
	r := PlannerResultV3{Plan: &PlanV3{Delivery: DeliveryTranscodeHLSV3}, PlayMethod: PlayTranscode, TargetVideoCodec: "h264", TargetResolution: "1920p"}
	r.Plan.EffectiveRecipe.Height = new(1920)
	r.Plan.EffectiveRecipe.Width = new(1080)
	if p.AllowsDelivery(file, r) {
		t.Fatal("encoder can autorotate before scale and output 3414x1920")
	}
}

func TestEngineMediaBudget(t *testing.T) {
	policy := engineVideoPolicy(engine.Bitrate, "limit")
	policy.Engine.Trace.Winners[0].Value.Kbps = 5000
	for _, codec := range []string{"h264", "hevc"} {
		for _, total := range []int{4000, 5000, 12000, 0} {
			in := bitratePolicyFixtureV3()
			in.Request = cellularCapDirectPlayRequestV3()
			in.Request.QualityPreference = QualityOriginalV3
			f := cellularCapFixtureFileV3(total, 1920, 1080, codec, "1080p")
			if codec == "h264" {
				f.VideoTracks[0].Level = 51
			}
			f.VideoTracks[0].Bitrate = max(0, total-192)
			f.AudioTracks[0].Bitrate = 192
			in.RequestedFile, in.EffectiveFile = f, f
			in.CopyPolicy = policy
			result := PlanPlaybackV3(in)
			if total == 0 && result.Plan == nil && result.Terminal != nil && result.Terminal.Reason == TerminalBitratePolicyUnavailableV3 {
				continue
			}
			if result.Plan == nil {
				t.Fatalf("%s %d: %+v", codec, total, result.Terminal)
			}
			if total == 4000 || total == 5000 {
				if result.PlayMethod != PlayDirect {
					t.Fatalf("lost copy %s %d: %s %s", codec, total, result.PlayMethod, result.Plan.DecisionReason)
				}
				f.AudioTracks[0].Bitrate = 6000
				if policy.AllowsDelivery(f, result) {
					t.Fatal("oversized track")
				}
				result = PlanPlaybackV3(in)
			}
			if result.Plan == nil || result.PlayMethod != PlayTranscode || result.TargetBitrateKbps <= 0 || result.TargetAudioBitrateKbps <= 0 || result.TargetBitrateKbps+result.TargetAudioBitrateKbps > 4750 {
				t.Fatalf("encode %s %d: %+v", codec, total, result)
			}
			t.Logf("%s source %d, video %d, audio %d", codec, total, result.TargetBitrateKbps, result.TargetAudioBitrateKbps)
			bad := result
			bad.TargetBitrateKbps = 5000
			if policy.AllowsDelivery(f, bad) {
				t.Fatal("worker budget drift")
			}
			viewer := 3000
			in.Request.BandwidthCapKbps = &viewer
			in.ServerBitrateCapKbps = 3500
			result = PlanPlaybackV3(in)
			if result.Plan == nil || result.TargetBitrateKbps+result.TargetAudioBitrateKbps > viewer || policy.WithBudget(viewer, 3500).MediaBudget() != 3000 {
				t.Fatal("viewer budget")
			}
			in.Settings.TranscodeEnabled = false
			if PlanPlaybackV3(in).Plan != nil {
				t.Fatal("conversion prohibition ignored")
			}
		}
	}
}

func TestEngineBudgetRemux(t *testing.T) {
	p := engineVideoPolicy(engine.Bitrate, "limit")
	p.Engine.Trace.Winners[0].Value.Kbps = 5000
	f := cellularCapFixtureFileV3(4000, 1920, 1080, "h264", "1080p")
	f.VideoTracks[0].Bitrate = 4950
	f.AudioTracks[0].Bitrate = 32
	remux := PlannerResultV3{PlayMethod: PlayRemux, Plan: &PlanV3{Delivery: DeliveryRemuxHLSV3}, TargetVideoCodec: "copy"}
	if !p.AllowsDelivery(f, remux) {
		t.Fatal("copy expected")
	}
	remux.TranscodeAudio = true
	if p.AllowsDelivery(f, remux) {
		t.Fatal("replacement audio exceeds budget")
	}
	f.VideoTracks[0].Bitrate = 4808
	if !p.AllowsDelivery(f, remux) {
		t.Fatal("equality must fit")
	}
	if p.WithBudget(0, 3000).AllowsDelivery(f, remux) {
		t.Fatal("server limit lost")
	}
}
