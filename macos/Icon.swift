import AppKit
for n in [16,32,128,256,512] {
    for scale in [1,2] {
        let pixels=n*scale
        let canvas=NSBitmapImageRep(bitmapDataPlanes:nil,pixelsWide:pixels,pixelsHigh:pixels,bitsPerSample:8,samplesPerPixel:4,hasAlpha:true,isPlanar:false,colorSpaceName:.deviceRGB,bytesPerRow:0,bitsPerPixel:0)!
        let graphics=NSGraphicsContext(bitmapImageRep:canvas)!
        NSGraphicsContext.current=graphics
        let c=graphics.cgContext
        c.scaleBy(x:CGFloat(pixels)/1024,y:CGFloat(pixels)/1024)
        let shape=NSBezierPath(roundedRect:NSRect(x:65,y:65,width:894,height:894),xRadius:212,yRadius:212)
        NSGradient(starting:NSColor(red:0.03,green:0.12,blue:0.25,alpha:1),ending:NSColor(red:0.03,green:0.47,blue:0.53,alpha:1))!.draw(in:shape,angle:65)
        c.setStrokeColor(NSColor.white.cgColor)
        c.setLineWidth(64)
        c.setLineCap(.round)
        c.setLineJoin(.round)
        for _ in 0..<2 {
            c.move(to:CGPoint(x:240,y:640))
            c.addLine(to:CGPoint(x:784,y:640))
            c.move(to:CGPoint(x:650,y:774))
            c.addLine(to:CGPoint(x:784,y:640))
            c.addLine(to:CGPoint(x:650,y:506))
            c.strokePath()
            c.translateBy(x:1024,y:1024)
            c.scaleBy(x:-1,y:-1)
        }
        let suffix=scale==2 ? "@2x":""
        try canvas.representation(using:.png,properties:[:])!.write(to:URL(fileURLWithPath:"lab/AppIcon.iconset/icon_\(n)x\(n)\(suffix).png"))
    }
}
