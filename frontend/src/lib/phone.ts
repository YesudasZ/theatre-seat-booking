// Indian mobile numbers, checked with the same rule as the API, so the forms accept
// exactly the numbers the API accepts.

// Spaces, dashes, dots and brackets that people type between the digits.
const separators = /[ \-.()]/g

// Ten digits, the first one 6 to 9.
const mobileNumber = /^[6-9][0-9]{9}$/

const tenDigits = /^[0-9]{10}$/

// The 10-digit number, or null when the input is not an Indian mobile number.
// "+91 98765-43210", "919876543210" and "09876543210" all give "9876543210".
export function normalisePhone(input: string): string | null {
  let digits = input.replace(separators, '')
  // Only one prefix is dropped, and "91" or "0" only when the length shows it is a
  // prefix: "9123456789" is itself a valid 10-digit number.
  if (digits.startsWith('+91')) {
    digits = digits.slice(3)
  } else if (digits.startsWith('91') && digits.length === 12) {
    digits = digits.slice(2)
  } else if (digits.startsWith('0') && digits.length === 11) {
    digits = digits.slice(1)
  }
  return mobileNumber.test(digits) ? digits : null
}

// "98765 43210" from "9876543210". Anything else, such as the masked "••••••3210"
// of a booking fetched by its reference, comes back unchanged.
export function formatPhone(phone: string): string {
  if (!tenDigits.test(phone)) {
    return phone
  }
  return `${phone.slice(0, 5)} ${phone.slice(5)}`
}
