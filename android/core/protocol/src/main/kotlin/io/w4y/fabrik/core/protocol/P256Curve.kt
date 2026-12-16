package io.w4y.fabrik.core.protocol

import java.math.BigInteger

/**
 * Pure-Kotlin NIST P-256 (secp256r1) arithmetic for the fabrik-pair-pake-v1 protocol.
 *
 * Public points are affine coordinates or infinity. Addition and doubling use Jacobian
 * coordinates internally, and scalar multiplication always iterates a fixed 256 bits.
 */
object P256Curve {
    private const val HEX_RADIX = 16
    private const val BYTE_MASK = 0xFF
    private const val COORDINATE_BYTES = 32
    private const val UNCOMPRESSED_POINT_BYTES = 65
    private const val COMPRESSED_POINT_BYTES = 33
    private const val UNCOMPRESSED_PREFIX = 0x04
    private const val COMPRESSION_EVEN = 0x02
    private const val COMPRESSION_ODD = 0x03
    private const val COORDINATE_START = 1
    private const val Y_START = 33
    private const val SCALAR_BITS = 256

    private const val PRIME_HEX = "ffffffff00000001000000000000000000000000ffffffffffffffffffffffff"
    private const val ORDER_HEX = "ffffffff00000000ffffffffffffffffbce6faada7179e84f3b9cac2fc632551"
    private const val B_HEX = "5ac635d8aa3a93e7b3ebbd55769886bc651d06b0cc53b0f63bce3c3e27d2604b"
    private const val GX_HEX = "6b17d1f2e12c4247f8bce6e563a440f277037d812deb33a0f4a13945d898c296"
    private const val GY_HEX = "4fe342e2fe1a7f9b8ee7eb4a7c0f9e162bce33576b315ececbb6406837bf51f5"
    private const val M_COMPRESSED_HEX =
        "02886e2f97ace46e55ba9dd7242579f2993b64e16ef3dcab95afd497333d8fa12f"
    private const val N_COMPRESSED_HEX =
        "03d8bbd6c639c62937b04d997f38c3770719c629d7014d49a24b4f98baa1292b49"

    /** Affine P-256 point, or the group identity when [isInfinity] is true. */
    class Point internal constructor(
        val x: BigInteger,
        val y: BigInteger,
        val isInfinity: Boolean,
    ) {
        override fun equals(other: Any?): Boolean {
            if (this === other) return true
            if (other !is Point) return false
            return isInfinity == other.isInfinity && x == other.x && y == other.y
        }

        override fun hashCode(): Int {
            var result = x.hashCode()
            result = 31 * result + y.hashCode()
            result = 31 * result + isInfinity.hashCode()
            return result
        }

        override fun toString(): String =
            if (isInfinity) {
                "Point(infinity)"
            } else {
                "Point(x=${x.toString(16)}, y=${y.toString(16)})"
            }

        companion object {
            /** The point at infinity (group identity). */
            val INFINITY: Point = Point(BigInteger.ZERO, BigInteger.ZERO, true)
        }
    }

    /** The point at infinity. */
    val INFINITY: Point = Point.INFINITY

    /** Prime field modulus p. */
    val PRIME: BigInteger = BigInteger(PRIME_HEX, HEX_RADIX)

    /** Group order n. */
    val ORDER: BigInteger = BigInteger(ORDER_HEX, HEX_RADIX)

    /** Curve coefficient a = p - 3. */
    val A: BigInteger = PRIME.subtract(BigInteger.valueOf(3))

    /** Curve coefficient b. */
    val B: BigInteger = BigInteger(B_HEX, HEX_RADIX)

    private val SQRT_EXPONENT: BigInteger = PRIME.add(BigInteger.ONE).shiftRight(2)

    private val JACOBIAN_INFINITY: Jacobian =
        Jacobian(BigInteger.ZERO, BigInteger.ONE, BigInteger.ZERO)

    /** Standard P-256 generator G. */
    val G: Point = Point(
        BigInteger(GX_HEX, HEX_RADIX),
        BigInteger(GY_HEX, HEX_RADIX),
        false,
    )

    /** RFC 9382 P-256 SPAKE2 point M. */
    val M: Point = decompressPoint(HexCodec.decode(M_COMPRESSED_HEX))

    /** RFC 9382 P-256 SPAKE2 point N. */
    val N: Point = decompressPoint(HexCodec.decode(N_COMPRESSED_HEX))

    init {
        require(isOnCurve(G)) { "P-256 generator is not on the curve" }
        require(isOnCurve(M)) { "P-256 M is not on the curve" }
        require(isOnCurve(N)) { "P-256 N is not on the curve" }
    }

    /** Reports whether [point] is a finite point on y^2 = x^3 - 3x + b over F_p. */
    fun isOnCurve(point: Point): Boolean {
        if (point.isInfinity) return false
        if (!isCoordinate(point.x) || !isCoordinate(point.y)) return false
        return point.y.multiply(point.y).mod(PRIME) == curveRhs(point.x)
    }

    /** Decodes a 65-byte uncompressed SEC1 point and validates it strictly. */
    fun decodeUncompressed(bytes: ByteArray): Point {
        require(bytes.size == UNCOMPRESSED_POINT_BYTES) {
            "uncompressed P-256 point must be $UNCOMPRESSED_POINT_BYTES bytes, got ${bytes.size}"
        }
        require((bytes[0].toInt() and BYTE_MASK) == UNCOMPRESSED_PREFIX) {
            "uncompressed P-256 point must start with 0x04"
        }
        val x = BigInteger(1, bytes.copyOfRange(COORDINATE_START, Y_START))
        val y = BigInteger(1, bytes.copyOfRange(Y_START, UNCOMPRESSED_POINT_BYTES))
        val point = Point(x, y, false)
        require(isOnCurve(point)) { "point is not on P-256" }
        return point
    }

    /** Encodes a finite [point] as 65-byte uncompressed SEC1: 0x04 || x || y. */
    fun encodeUncompressed(point: Point): ByteArray {
        require(!point.isInfinity) { "cannot encode point at infinity" }
        require(isOnCurve(point)) { "point is not on P-256" }
        val out = ByteArray(UNCOMPRESSED_POINT_BYTES)
        out[0] = UNCOMPRESSED_PREFIX.toByte()
        toFixedBytes(point.x, COORDINATE_BYTES).copyInto(out, COORDINATE_START)
        toFixedBytes(point.y, COORDINATE_BYTES).copyInto(out, Y_START)
        return out
    }

    /** Decompresses a 33-byte SEC1 point using square root exponent (p + 1) / 4. */
    fun decompressPoint(compressed: ByteArray): Point {
        require(compressed.size == COMPRESSED_POINT_BYTES) {
            "compressed P-256 point must be $COMPRESSED_POINT_BYTES bytes, got ${compressed.size}"
        }
        val prefix = compressed[0].toInt() and BYTE_MASK
        require(prefix == COMPRESSION_EVEN || prefix == COMPRESSION_ODD) {
            "compressed P-256 point must start with 0x02 or 0x03"
        }
        val x = BigInteger(1, compressed.copyOfRange(COORDINATE_START, COMPRESSED_POINT_BYTES))
        require(isCoordinate(x)) { "x coordinate out of range" }
        val rhs = curveRhs(x)
        val candidateY = rhs.modPow(SQRT_EXPONENT, PRIME)
        require(candidateY.multiply(candidateY).mod(PRIME) == rhs) {
            "compressed point is not on P-256"
        }
        val wantOdd = prefix == COMPRESSION_ODD
        val y = if (candidateY.testBit(0) == wantOdd) candidateY else PRIME.subtract(candidateY)
        val point = Point(x, y, false)
        require(isOnCurve(point)) { "decompressed point is not on P-256" }
        return point
    }

    /** Encodes a scalar in [0, n-1] as 32 big-endian bytes. */
    fun encodeScalar(scalar: BigInteger): ByteArray {
        require(scalar.signum() >= 0 && scalar < ORDER) { "scalar must be in [0, n-1]" }
        return toFixedBytes(scalar, COORDINATE_BYTES)
    }

    /** Adds two valid P-256 points, returning [INFINITY] when they cancel. */
    fun add(a: Point, b: Point): Point {
        require(isValidOperand(a) && isValidOperand(b)) {
            "points must be on P-256 or infinity"
        }
        return fromJacobian(jacobianAdd(toJacobian(a), toJacobian(b)))
    }

    /** Returns the additive inverse of [point]. */
    fun negate(point: Point): Point {
        require(isValidOperand(point)) { "point must be on P-256 or infinity" }
        if (point.isInfinity) return INFINITY
        val y = if (point.y.signum() == 0) BigInteger.ZERO else PRIME.subtract(point.y)
        return Point(point.x, y, false)
    }

    /** Returns a - b. */
    fun subtract(a: Point, b: Point): Point = add(a, negate(b))

    /** Multiplies [point] by a non-negative scalar of at most 256 bits. */
    fun scalarMultiply(scalar: BigInteger, point: Point): Point {
        require(scalar.signum() >= 0) { "scalar must be non-negative" }
        require(scalar.bitLength() <= SCALAR_BITS) { "scalar must be at most $SCALAR_BITS bits" }
        require(isValidOperand(point)) { "point must be on P-256 or infinity" }
        if (scalar.signum() == 0 || point.isInfinity) return INFINITY
        val base = toJacobian(point)
        var result = JACOBIAN_INFINITY
        for (bit in SCALAR_BITS - 1 downTo 0) {
            result = jacobianDouble(result)
            if (scalar.testBit(bit)) {
                result = jacobianAdd(result, base)
            }
        }
        return fromJacobian(result)
    }

    private fun isCoordinate(value: BigInteger): Boolean =
        value.signum() >= 0 && value < PRIME

    private fun isValidOperand(point: Point): Boolean =
        point.isInfinity || isOnCurve(point)

    private fun curveRhs(x: BigInteger): BigInteger {
        val x2 = x.multiply(x).mod(PRIME)
        val x3 = x2.multiply(x).mod(PRIME)
        return x3.add(A.multiply(x).mod(PRIME)).add(B).mod(PRIME)
    }

    private fun toFixedBytes(value: BigInteger, size: Int): ByteArray {
        val raw = value.toByteArray()
        val offset = if (raw.size > size && raw[0].toInt() == 0) 1 else 0
        val length = raw.size - offset
        require(length <= size) { "value does not fit in $size bytes" }
        val out = ByteArray(size)
        raw.copyInto(out, size - length, offset, raw.size)
        return out
    }

    private fun toJacobian(point: Point): Jacobian =
        if (point.isInfinity) JACOBIAN_INFINITY else Jacobian(point.x, point.y, BigInteger.ONE)

    private fun fromJacobian(point: Jacobian): Point {
        if (point.z.signum() == 0) return INFINITY
        val zInv = point.z.modInverse(PRIME)
        val zInv2 = zInv.multiply(zInv).mod(PRIME)
        val zInv3 = zInv2.multiply(zInv).mod(PRIME)
        val x = point.x.multiply(zInv2).mod(PRIME)
        val y = point.y.multiply(zInv3).mod(PRIME)
        return Point(x, y, false)
    }

    private fun jacobianDouble(point: Jacobian): Jacobian {
        if (point.z.signum() == 0 || point.y.signum() == 0) return JACOBIAN_INFINITY
        val xx = point.x.multiply(point.x).mod(PRIME)
        val yy = point.y.multiply(point.y).mod(PRIME)
        val yyyy = yy.multiply(yy).mod(PRIME)
        val zz = point.z.multiply(point.z).mod(PRIME)
        val zzzz = zz.multiply(zz).mod(PRIME)
        val s = point.x.multiply(yy).shiftLeft(2).mod(PRIME)
        val m = xx.shiftLeft(1).add(xx).add(A.multiply(zzzz)).mod(PRIME)
        val x3 = m.multiply(m).subtract(s.shiftLeft(1)).mod(PRIME)
        val y3 = m.multiply(s.subtract(x3)).subtract(yyyy.shiftLeft(3)).mod(PRIME)
        val z3 = point.y.multiply(point.z).shiftLeft(1).mod(PRIME)
        return Jacobian(x3, y3, z3)
    }

    private fun jacobianAdd(p: Jacobian, q: Jacobian): Jacobian {
        if (p.z.signum() == 0) return q
        if (q.z.signum() == 0) return p
        val z1z1 = p.z.multiply(p.z).mod(PRIME)
        val z2z2 = q.z.multiply(q.z).mod(PRIME)
        val u1 = p.x.multiply(z2z2).mod(PRIME)
        val u2 = q.x.multiply(z1z1).mod(PRIME)
        val s1 = p.y.multiply(q.z).mod(PRIME).multiply(z2z2).mod(PRIME)
        val s2 = q.y.multiply(p.z).mod(PRIME).multiply(z1z1).mod(PRIME)
        if (u1 == u2) {
            return if (s1 == s2) jacobianDouble(p) else JACOBIAN_INFINITY
        }
        val h = u2.subtract(u1).mod(PRIME)
        val r = s2.subtract(s1).mod(PRIME)
        val hh = h.multiply(h).mod(PRIME)
        val hhh = hh.multiply(h).mod(PRIME)
        val u1hh = u1.multiply(hh).mod(PRIME)
        val x3 = r.multiply(r).mod(PRIME).subtract(hhh).subtract(u1hh.shiftLeft(1)).mod(PRIME)
        val y3 = r.multiply(u1hh.subtract(x3)).subtract(s1.multiply(hhh)).mod(PRIME)
        val z3 = h.multiply(p.z).mod(PRIME).multiply(q.z).mod(PRIME)
        return Jacobian(x3, y3, z3)
    }

    private class Jacobian(
        val x: BigInteger,
        val y: BigInteger,
        val z: BigInteger,
    )
}
