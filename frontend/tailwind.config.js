/** @type {import('tailwindcss').Config} */
export default {
  content: ["./index.html", "./src/**/*.{ts,tsx}"],
  theme: {
    extend: {
      colors: {
        primary: "#6a7fdb",
        ink:     "#1a1b1f",
        success: "#6ec78b",
        error:   "#c72525",
        warning: "#ffad05",
        light:   "#f1f3fc",
      },
    },
  },
  plugins: [],
};
