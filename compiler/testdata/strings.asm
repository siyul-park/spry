; O0
func __main__.<module>
@b0:
; strings.py:0
0000:	global.get 0x0000
0003:	local.set 0x00
0005:	local.get 0x00
0007:	i32.eqz
0008:	br_if L0014
@b1:
0011:	br L0109
@b2:
L0014:
0014:	i32.const 0x00000000
0019:	i32.eqz
0020:	global.set 0x0000
0023:	const.get 0x0000
0026:	global.set 0x0001
0029:	const.get 0x0001
0032:	global.set 0x0002
; strings.py:5
0035:	const.get 0x0002
0038:	i64.const 0x0000000000000003
0047:	const.get 0x0003
0050:	call
0051:	local.set 0x01
0053:	const.get 0x0004
0056:	const.get 0x0005
0059:	call
0060:	local.set 0x02
0062:	local.get 0x01
0064:	const.get 0x0006
0067:	string.concat
0068:	local.get 0x02
0070:	const.get 0x0007
0073:	call
0074:	string.concat
0075:	const.get 0x0006
0078:	string.concat
0079:	const.get 0x0008
0082:	const.get 0x0009
0085:	string.lt
0086:	const.get 0x000A
0089:	call
0090:	string.concat
0091:	const.get 0x000B
0094:	string.concat
0095:	const.get 0x000C
0098:	call
; strings.py:6
0099:	const.get 0x000D
0102:	const.get 0x000C
0105:	call
0106:	br L0109
L0109:
0109:	nop

func __main__.greet
.local 0 name
.local 1 n
@b0:
; strings.py:2
0000:	local.get 0x01
0002:	const.get 0x0007
0005:	call
0006:	local.set 0x02
0008:	const.get 0x000E
0011:	local.get 0x00
0013:	string.concat
0014:	const.get 0x0006
0017:	string.concat
0018:	local.get 0x02
0020:	string.concat
0021:	return
; O2
func __main__.<module>
; strings.py:0
0000:	global.get 0x0000
0003:	local.tee 0x00
0005:	const.get 0x000F
0008:	i32.ne
0009:	br_if L0104
0012:	const.get 0x0010
0015:	global.set 0x0000
0018:	const.get 0x0000
0021:	global.set 0x0001
0024:	const.get 0x0001
0027:	global.set 0x0002
; strings.py:5
0030:	const.get 0x0002
0033:	i64.const 0x0000000000000003
0042:	const.get 0x0003
0045:	call
0046:	local.set 0x01
0048:	const.get 0x0004
0051:	const.get 0x0005
0054:	call
0055:	local.set 0x02
0057:	local.get 0x01
0059:	const.get 0x0006
0062:	string.concat
0063:	local.get 0x02
0065:	const.get 0x0007
0068:	call
0069:	string.concat
0070:	const.get 0x0006
0073:	string.concat
0074:	const.get 0x0008
0077:	const.get 0x0009
0080:	string.lt
0081:	const.get 0x000A
0084:	call
0085:	string.concat
0086:	const.get 0x000B
0089:	string.concat
0090:	const.get 0x000C
0093:	call
; strings.py:6
0094:	const.get 0x000D
0097:	const.get 0x000C
0100:	call
0101:	br L0104
L0104:

func __main__.greet
; strings.py:2
0000:	local.get 0x01
0002:	const.get 0x0007
0005:	call
0006:	local.set 0x02
0008:	const.get 0x000E
0011:	local.get 0x00
0013:	string.concat
0014:	const.get 0x0006
0017:	string.concat
0018:	local.get 0x02
0020:	string.concat
0021:	return
