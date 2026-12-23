shader_type canvas_item;

uniform float outline_enabled : hint_range(0.0, 1.0) = 0.0;
uniform float outline_width : hint_range(0.0, 3.0) = 2.0;
uniform vec4 outline_color : source_color = vec4(1.0, 1.0, 1.0, 1.0);
uniform vec2 frame_uv_min = vec2(0.0, 0.0);
uniform vec2 frame_uv_max = vec2(1.0, 1.0);

varying vec4 v_modulate;

void vertex() {
	v_modulate = COLOR;
	float pad = outline_enabled > 0.5 ? ceil(outline_width) : 0.0;
	vec2 frame_center = 0.5 * (frame_uv_min + frame_uv_max);
	vec2 expand_dir = sign(UV - frame_center);
	VERTEX += expand_dir * pad;
	UV += expand_dir * pad * TEXTURE_PIXEL_SIZE;
}

float sample_frame_alpha(sampler2D tex, vec2 uv, vec2 ps) {
	vec2 center_uv = (floor(uv / ps) + 0.5) * ps;
	if (center_uv.x < frame_uv_min.x || center_uv.x > frame_uv_max.x ||
	    center_uv.y < frame_uv_min.y || center_uv.y > frame_uv_max.y) {
		return 0.0;
	}
	return textureLod(tex, center_uv, 0.0).a;
}

void fragment() {
	vec2 ps = TEXTURE_PIXEL_SIZE;
	vec2 center_uv = (floor(UV / ps) + 0.5) * ps;
	bool in_frame = center_uv.x >= frame_uv_min.x && center_uv.x <= frame_uv_max.x &&
	                center_uv.y >= frame_uv_min.y && center_uv.y <= frame_uv_max.y;
	vec4 tex = in_frame ? textureLod(TEXTURE, center_uv, 0.0) * v_modulate : vec4(0.0);

	float max_d2 = outline_width * outline_width + 1.0;
	float neighbor_a = 0.0;
	for (int dy = -3; dy <= 3; dy++) {
		for (int dx = -3; dx <= 3; dx++) {
			float d2 = float(dx * dx + dy * dy);
			if (d2 > 0.0 && d2 <= max_d2) {
				vec2 offset = vec2(float(dx), float(dy)) * ps;
				neighbor_a = max(neighbor_a, sample_frame_alpha(TEXTURE, center_uv + offset, ps));
			}
		}
	}

	float show_outline = (outline_enabled > 0.5 && outline_width > 0.0 && neighbor_a > 0.1) ? 1.0 : 0.0;
	vec4 outline_col = vec4(outline_color.rgb, outline_color.a * v_modulate.a * show_outline);
	COLOR = mix(outline_col, tex, step(0.1, tex.a));
}
