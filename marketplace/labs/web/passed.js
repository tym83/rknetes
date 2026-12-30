// Which labs this browser has solved.
const key = "rknetes-labs";
const passed = () => new Set(JSON.parse(localStorage.getItem(key) ?? "[]"));

export const isPassed = (lab) => passed().has(lab);
export const pass = (lab) => localStorage.setItem(key, JSON.stringify([...passed().add(lab)]));
