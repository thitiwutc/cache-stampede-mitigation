import http from "k6/http";

export const options = {
  vus: 20,
  duration: "2m",
};

export default function () {
  http.get("http://localhost:60100");
}
