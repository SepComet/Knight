shader_type canvas_item;

uniform sampler2D screen_texture : hint_screen_texture, repeat_disable, filter_nearest;
uniform int wave_count = 0;
uniform vec4 wave_geom[4];
uniform vec4 wave_style[4];

void fragment() {
	vec2 offset = vec2(0.0);
	float rim_boost = 0.0;

	for (int i = 0; i < 4; i++) {
		if (i >= wave_count) {
			break;
		}
		vec4 geom = wave_geom[i];
		vec4 style = wave_style[i];
		float thickness = max(0.002, geom.w);
		vec2 d = SCREEN_UV - geom.xy;
		d.x *= style.y;
		float dist = length(d);
		float band = 1.0 - smoothstep(0.0, thickness, abs(dist - geom.z));
		vec2 dir = dist > 0.0001 ? normalize(SCREEN_UV - geom.xy) : vec2(0.0, -1.0);
		float profile = sin(((dist - geom.z) / thickness) * 3.14159265) * band;
		offset += dir * (profile * style.x);
		rim_boost += band * style.z;
	}

	vec2 sample_uv = clamp(SCREEN_UV + offset, vec2(0.001), vec2(0.999));
	vec4 col = textureLod(screen_texture, sample_uv, 0.0);
	col.rgb *= (1.0 + rim_boost);
	COLOR = col;
}
