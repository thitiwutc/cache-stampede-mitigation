// Import the http module to make HTTP requests. From this point, you can use `http` methods to make HTTP requests.
import http from "k6/http";

// Import the sleep function to introduce delays. From this point, you can use the `sleep` function to introduce delays in your test script.
import { sleep } from "k6";

export const options = {
  // Define the number of iterations for the test
  vus: 10,
  duration: "30s",
};

// The default exported function is gonna be picked up by k6 as the entry point for the test script. It will be executed repeatedly in "iterations" for the whole duration of the test.
export default function () {
  // Make a GET request to the target URL
  http.get("http://localhost:60100");

  // Sleep for 1 second to simulate real-world usage
  sleep(1);
}
