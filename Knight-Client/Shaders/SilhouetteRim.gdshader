shader_type canvas_item;

uniform vec4 silhouette_color : source_color = vec4(0.035, 0.05, 0.085, 1.0);
uniform vec4 rim_color : source_color = vec4(1.0, 0.56, 0.16, 1.0);
uniform vec2 light_dir = vec2(1.0, 0.0);
uniform vec2 frame_uv_min = vec2(0.0, 0.0);
uniform vec2 frame_uv_max = vec2(1.0, 1.0);
uniform float rim_strength : hint_range(0.0, 2.0) = 0.85;

void fragment() {
	vec4 tex = texture(TEXTURE, UV);
	if (tex.a < 0.1) {
		discard;
	}

	vec2 step_uv = normalize(light_dir) * TEXTURE_PIXEL_SIZE * 1.1;
	vec2 neighbor_uv = UV + step_uv;
	float neighbor_a = 0.0;
	if (neighbor_uv.x >= frame_uv_min.x && neighbor_uv.x <= frame_uv_max.x &&
	    neighbor_uv.y >= frame_uv_min.y && neighbor_uv.y <= frame_uv_max.y) {
		neighbor_a = texture(TEXTURE, neighbor_uv).a;
	}

	float is_edge = 1.0 - smoothstep(0.05, 0.5, neighbor_a);
	float flicker = 0.88 + 0.12 * sin(TIME * 7.5 + UV.x * 12.0);
	float rim = is_edge * rim_strength * flicker;

	vec3 final_rgb = mix(silhouette_color.rgb, rim_color.rgb, clamp(rim, 0.0, 1.0));
	COLOR = vec4(final_rgb, tex.a * COLOR.a);
}
