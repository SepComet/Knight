shader_type canvas_item;
render_mode blend_add;

uniform float speed : hint_range(0.5, 5.0) = 2.2;
uniform float turbulence : hint_range(0.1, 2.0) = 0.85;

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

float fbm(vec2 p) {
	float v = 0.0;
	float a = 0.5;
	for (int i = 0; i < 4; i++) {
		v += a * noise(p);
		p *= 2.05;
		a *= 0.5;
	}
	return v;
}

void fragment() {
	// UV.y = 1.0 at bottom (base of fire), 0.0 at top (tip)
	float h = 1.0 - UV.y;
	float x = (UV.x - 0.5) * 2.0;

	// Upward-scrolling turbulent distortion stronger toward the top
	vec2 q = vec2(x * 2.4, h * 3.0 - TIME * speed);
	float n1 = fbm(q);
	float n2 = fbm(q * 1.8 + vec2(2.3, -TIME * speed * 0.7));
	float sway = (n1 - 0.5) * turbulence * (0.25 + h * 0.85);

	// Tapered teardrop flame envelope
	float width_profile = mix(0.52, 0.04, pow(h, 0.82));
	float d = abs(x + sway) / max(0.02, width_profile);

	// Flame density modulated by turbulence
	float base_mask = smoothstep(1.15, 0.15, d) * smoothstep(0.0, 0.14, h) * smoothstep(1.0, 0.18, h);
	float flame = clamp(base_mask * (0.65 + 0.85 * n2) - h * 0.22, 0.0, 1.0);
	flame = smoothstep(0.08, 0.88, flame);

	// Blackbody-like color ramp: deep red-orange -> amber -> bright yellow-white core
	vec3 deep_orange = vec3(0.92, 0.24, 0.04);
	vec3 amber = vec3(1.0, 0.56, 0.10);
	vec3 hot_core = vec3(1.0, 0.94, 0.65);

	vec3 col = mix(deep_orange, amber, smoothstep(0.15, 0.55, flame));
	float core_heat = flame * (1.0 - h * 0.72);
	col = mix(col, hot_core, smoothstep(0.45, 0.82, core_heat));

	COLOR = vec4(col * flame * 1.25, flame);
}
