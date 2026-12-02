shader_type canvas_item;
render_mode blend_add;

uniform vec4 light_color : source_color = vec4(1.0, 0.50, 0.14, 1.0);
uniform vec4 core_color : source_color = vec4(1.0, 0.78, 0.36, 1.0);
uniform float intensity : hint_range(0.0, 2.0) = 0.88;

float hash(vec2 p) {
	return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453123);
}

float noise(vec2 p) {
	vec2 i = floor(p);
	vec2 f = fract(p);
	vec2 u = f * f * (3.0 - 2.0 * f);
	return mix(
		mix(hash(i + vec2(0.0, 0.0)), hash(i + vec2(1.0, 0.0)), u.x),
		mix(hash(i + vec2(0.0, 1.0)), hash(i + vec2(1.0, 1.0)), u.x),
		u.y
	);
}

void fragment() {
	vec2 centered = UV - vec2(0.5, 0.56);
	// Slightly wider horizontal propagation on the cavern floor & walls
	vec2 scaled = vec2(centered.x * 1.65, centered.y * 2.1);
	float dist = length(scaled);

	// Subtle organic flicker + outward heat wave
	float flicker = 0.90
		+ 0.06 * sin(TIME * 6.8)
		+ 0.04 * sin(TIME * 13.7 + 1.2)
		+ 0.05 * (noise(vec2(TIME * 3.2, dist * 3.0 - TIME * 1.6)) - 0.5);

	// Smooth physical-inspired light falloff (zero banding)
	float radial = exp(-dist * 3.3 * (2.0 - flicker)) / (1.0 + dist * dist * 5.5);
	float edge_fade = smoothstep(1.0, 0.22, dist);

	// Warm floor bounce ellipse
	vec2 floor_uv = vec2((UV.x - 0.5) * 1.9, (UV.y - 0.64) * 5.8);
	float floor_dist = length(floor_uv);
	float floor_bounce = exp(-floor_dist * 2.4) * smoothstep(1.0, 0.15, floor_dist) * 0.48;

	float total = (radial * edge_fade + floor_bounce) * intensity * flicker;
	vec3 col = mix(light_color.rgb, core_color.rgb, clamp(radial * 1.4, 0.0, 1.0));
	COLOR = vec4(col * total, clamp(total, 0.0, 1.0));
}
