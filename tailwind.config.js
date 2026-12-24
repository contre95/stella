/** @type {import('tailwindcss').Config} */
module.exports = {
  content: ["./views/**/*.html"],
  darkMode: "class",
  theme: {
    extend: {
      fontFamily: {
        sans: ["Inter", "Noto Sans JP", "ui-sans-serif", "system-ui", "-apple-system", "Segoe UI", "Roboto", "sans-serif"],
      },
      colors: {
        gray: {
          50: "#fafafa", 100: "#f4f3f6", 200: "#e6e4ea", 300: "#d3d0da", 400: "#8b8894",
          500: "#6b6875", 600: "#514e59", 700: "#3b3b45", 800: "#25242b", 900: "#17151c", 950: "#0e0e11",
        },
        pink: {
          50:  "#fdf2f8",
          100: "#fce7f3",
          200: "#fbcfe8",
          300: "#f9a8d4",
          400: "#f472b6",
          500: "#ec4899",
          600: "#db2777",
          700: "#be185d",
          800: "#9d174d",
          900: "#831843",
          950: "#500724",
        }
      }
    }
  }
};
