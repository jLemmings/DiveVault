// Wave geometry for the waterline, the swell and open water.
// Every wave is a true sine made of smooth quadratic halves, and every period divides the 1440-unit view,
// so sliding a wave by exactly one view width (WAVE_SPAN) lands it on itself: the loop never shows a seam.

export const WAVE_SPAN = 1440;

function crests(level, amplitude, period) {
  if (WAVE_SPAN % period) throw new Error(`A wave period must divide ${WAVE_SPAN}, not ${period}.`);
  const half = period / 2;
  // Two view widths and one period spare, so the wave still covers the view after sliding one width.
  const end = WAVE_SPAN * 2 + period;
  let path = `M0 ${level}Q${period / 4} ${level - amplitude} ${half} ${level}`;
  for (let x = half + half; x <= end; x += half) path += `T${x} ${level}`;
  return { path };
}

// A filled body of water whose surface is a wave, down to `floor`.
export function wavePath({ level, amplitude, period, floor }) {
  return `${crests(level, amplitude, period).path}V${floor}H0Z`;
}

// A wave drawn as a line only, for contours in open water.
export function waveLine({ level, amplitude, period }) {
  return crests(level, amplitude, period).path;
}
