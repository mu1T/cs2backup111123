package vcfg

// defaultConvars holds curated CS2 engine default values for competitive settings
// (Layer 1 of the four-layer Config Profile).
var defaultConvars = map[string]string{
	// Mouse & Sensitivity
	"sensitivity":            "1.25",
	"zoom_sensitivity_ratio": "1",
	"m_yaw":                  "0.022",
	"sensitivity_y_scale":    "1",

	// Radar & HUD
	"cl_hud_radar_scale":       "1",
	"cl_radar_scale":           "0.7",
	"cl_radar_always_centered": "true",
	"cl_radar_rotate":          "true",
	"cl_radar_icon_scale_min":  "0.6",
	"hud_scaling":              "1",
	"cl_hud_color":             "0",
	"safezonex":                "1",
	"safezoney":                "1",

	// 2024-2026 Network & Telemetry
	"cl_predict_body_shot_fx":              "false",
	"cl_predict_head_shot_fx":              "false",
	"cl_predict_kill_ragdolls":             "true",
	"cl_net_buffer_ticks":                  "0",
	"cl_hud_telemetry_frametime_show":      "1",
	"cl_hud_telemetry_ping_show":           "1",
	"cl_hud_telemetry_net_misdelivery_show": "1",
	"cl_hud_telemetry_net_detailed":        "0",
	"rate":                                 "786432",
	"mm_dedicated_search_maxping":          "150",

	// Audio & Visuals
	"volume":                                       "1",
	"snd_voipvolume":                               "1",
	"snd_headphone_eq":                             "0",
	"snd_spatialize_lerp":                          "0",
	"snd_steamaudio_enable_perspective_correction": "true",
	"snd_mvp_volume":                               "0.2",
	"sound_device_override":                        "",
	"r_fullscreen_gamma":                           "2.2",
	"fps_max":                                      "400",
	"cl_spec_flashbang_opacity":                    "1",

	// Viewmodel (matches internal/viewmodel.Default())
	"viewmodel_fov":        "60",
	"viewmodel_offset_x":   "1",
	"viewmodel_offset_y":   "1",
	"viewmodel_offset_z":   "-1.5",
	"viewmodel_presetpos":  "1",
	"cl_prefer_lefthanded": "false",
}

// DefaultConvars returns a defensive copy of the curated CS2 engine default convars.
func DefaultConvars() map[string]string {
	out := make(map[string]string, len(defaultConvars))
	for k, v := range defaultConvars {
		out[k] = v
	}
	return out
}
